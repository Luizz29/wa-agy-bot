package features

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"go.mau.fi/whatsmeow/types"
)

const (
	slotRequestPending  = "pending"
	slotRequestApproved = "approved"
)

type SlotCoinRequest struct {
	ID            string `json:"id"`
	RequesterJID  string `json:"requester_jid"`
	RequesterName string `json:"requester_name"`
	ApproverJID   string `json:"approver_jid"`
	ApproverName  string `json:"approver_name"`
	GroupJID      string `json:"group_jid"`
	Amount        int    `json:"amount"`
	Status        string `json:"status"`
}

type SlotApprover struct {
	JID  string
	Name string
}

func canonicalSlotUserJID(raw string) string {
	jid, err := types.ParseJID(strings.TrimSpace(raw))
	if err != nil || jid.Server != types.DefaultUserServer {
		return ""
	}
	return jid.ToNonAD().String()
}

func canonicalSlotGroupJID(raw string) string {
	raw = strings.TrimSpace(raw)
	if jid, err := types.ParseJID(raw); err == nil && jid.Server == types.GroupServer {
		return jid.ToNonAD().String()
	}
	if raw != "" && !strings.Contains(raw, "@") {
		return types.NewJID(raw, types.GroupServer).String()
	}
	return ""
}

func groupSlotApprovers(participants []types.GroupParticipant, requester, botJID types.JID) []SlotApprover {
	requester, botJID = requester.ToNonAD(), botJID.ToNonAD()
	seen := make(map[string]bool, len(participants))
	approvers := make([]SlotApprover, 0, len(participants))
	for _, participant := range participants {
		jid := participant.PhoneNumber
		if jid.IsEmpty() || jid.Server != types.DefaultUserServer {
			jid = participant.JID
		}
		if jid.IsEmpty() || jid.Server != types.DefaultUserServer {
			continue // Never create coin accounts keyed only by an unresolved LID.
		}
		jid = jid.ToNonAD()
		key := jid.String()
		if jid == requester || (!botJID.IsEmpty() && jid == botJID) || seen[key] {
			continue
		}
		seen[key] = true
		approvers = append(approvers, SlotApprover{JID: key, Name: jid.User})
	}
	return approvers
}

func isSlotHelpRequest(rawArgs string) bool {
	parts := strings.Fields(rawArgs)
	return len(parts) > 0 && strings.EqualFold(parts[0], "help")
}

func parseSlotHelpRequest(rawArgs string) (int, error) {
	parts := strings.Fields(rawArgs)
	if len(parts) == 3 && strings.EqualFold(parts[0], "help") && strings.EqualFold(parts[1], "me") {
		parts = []string{parts[0], parts[2]}
	}
	if len(parts) != 2 || !strings.EqualFold(parts[0], "help") {
		return 0, fmt.Errorf("format: !slots help <jumlah> (atau !slots help me <jumlah>)")
	}
	amount, err := strconv.Atoi(parts[1])
	if err != nil || amount < 1 || amount > 1_000_000 {
		return 0, fmt.Errorf("jumlah bantuan harus 1–1.000.000 coin")
	}
	return amount, nil
}

func parseSlotCoinRequest(rawArgs string, mentionCount int) (int, error) {
	parts := strings.Fields(rawArgs)
	if len(parts) < 3 || !strings.EqualFold(parts[0], "request") || mentionCount != 1 || !strings.HasPrefix(parts[2], "@") {
		return 0, fmt.Errorf("format: !slots request <jumlah> @anggota")
	}
	amount, err := strconv.Atoi(parts[1])
	if err != nil || amount < 1 || amount > 1_000_000 {
		return 0, fmt.Errorf("jumlah request harus 1–1.000.000 coin")
	}
	return amount, nil
}

func (s *SocialStore) CreateSlotCoinRequests(requesterJID, requesterName, groupJID string, amount int, approvers []SlotApprover) ([]SlotCoinRequest, int, bool) {
	requester, err := types.ParseJID(requesterJID)
	if err != nil || requester.Server != types.DefaultUserServer {
		return nil, 0, false
	}
	requesterJID = requester.ToNonAD().String()
	groupJID = canonicalSlotGroupJID(groupJID)
	if groupJID == "" || amount < 1 || amount > 1_000_000 {
		return nil, 0, false
	}
	unique := make(map[string]SlotApprover, len(approvers))
	for _, approver := range approvers {
		jid, err := types.ParseJID(approver.JID)
		if err != nil || jid.Server != types.DefaultUserServer || jid.ToNonAD().String() == requesterJID {
			continue
		}
		approver.JID = jid.ToNonAD().String()
		unique[approver.JID] = approver
	}
	if len(unique) == 0 {
		return nil, 0, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data.SlotRequests == nil {
		s.data.SlotRequests = make(map[string]*SlotCoinRequest)
	}
	if s.data.Users == nil {
		s.data.Users = make(map[string]*UserProfile)
	}

	pending := make([]SlotCoinRequest, 0)
	for _, req := range s.data.SlotRequests {
		if req == nil || req.Status != slotRequestPending || req.RequesterJID != requesterJID || canonicalSlotGroupJID(req.GroupJID) != groupJID {
			continue
		}
		if req.Amount != amount {
			return nil, 0, false
		}
		pending = append(pending, *req)
	}
	if len(pending) > 0 {
		sort.Slice(pending, func(i, j int) bool { return pending[i].ApproverJID < pending[j].ApproverJID })
		return pending, len(pending), true // retry only re-notifies outstanding approvals
	}

	beforeProfiles := make(map[string]*UserProfile, 1)
	remember := func(jid string) {
		if _, seen := beforeProfiles[jid]; seen {
			return
		}
		if old := s.data.Users[jid]; old != nil {
			copy := *old
			beforeProfiles[jid] = &copy
		} else {
			beforeProfiles[jid] = nil
		}
	}
	remember(requesterJID)
	profile := s.data.Users[requesterJID]
	if profile == nil {
		profile = &UserProfile{JID: requesterJID, Name: requesterName, Coins: 200}
		s.data.Users[requesterJID] = profile
	}
	if profile.Coins == 0 {
		profile.Coins = 200
	}
	if strings.TrimSpace(requesterName) != "" {
		profile.Name = requesterName
	}

	oldNextID := s.data.NextSlotRequestID
	created := make([]SlotCoinRequest, 0, len(unique))
	newIDs := make([]string, 0, len(unique))
	for jid := range unique {
		s.data.NextSlotRequestID++
		id := fmt.Sprintf("%d", s.data.NextSlotRequestID)
		req := &SlotCoinRequest{ID: id, RequesterJID: requesterJID, RequesterName: requesterName, ApproverJID: jid, ApproverName: unique[jid].Name, GroupJID: groupJID, Amount: amount, Status: slotRequestPending}
		s.data.SlotRequests[id] = req
		newIDs = append(newIDs, id)
		created = append(created, *req)
	}
	if err := s.saveLocked(); err != nil {
		for _, id := range newIDs {
			delete(s.data.SlotRequests, id)
		}
		s.data.NextSlotRequestID = oldNextID
		for jid, old := range beforeProfiles {
			if old == nil {
				delete(s.data.Users, jid)
			} else {
				copy := *old
				s.data.Users[jid] = &copy
			}
		}
		return nil, 0, false
	}
	sort.Slice(created, func(i, j int) bool { return created[i].ApproverJID < created[j].ApproverJID })
	return created, len(created), true
}

func (s *SocialStore) CreateSlotCoinRequest(requesterJID, requesterName, approverJID, approverName, groupJID string, amount int) (SlotCoinRequest, bool) {
	requester, requesterErr := types.ParseJID(requesterJID)
	approver, approverErr := types.ParseJID(approverJID)
	groupJID = canonicalSlotGroupJID(groupJID)
	if requesterErr != nil || approverErr != nil || requester.Server != types.DefaultUserServer || approver.Server != types.DefaultUserServer || groupJID == "" {
		return SlotCoinRequest{}, false
	}
	requesterJID, approverJID = requester.ToNonAD().String(), approver.ToNonAD().String()
	s.mu.Lock()
	defer s.mu.Unlock()
	if amount < 1 || amount > 1_000_000 || requesterJID == approverJID {
		return SlotCoinRequest{}, false
	}
	s.getOrCreateUserLocked(requesterJID, requesterName)
	s.getOrCreateUserLocked(approverJID, approverName)
	if s.data.SlotRequests == nil {
		s.data.SlotRequests = make(map[string]*SlotCoinRequest)
	}
	for _, pending := range s.data.SlotRequests {
		if pending != nil && pending.Status == slotRequestPending && pending.RequesterJID == requesterJID && pending.ApproverJID == approverJID && canonicalSlotGroupJID(pending.GroupJID) == groupJID {
			return *pending, false
		}
	}
	s.data.NextSlotRequestID++
	id := fmt.Sprintf("%d", s.data.NextSlotRequestID)
	req := &SlotCoinRequest{ID: id, RequesterJID: requesterJID, RequesterName: requesterName, ApproverJID: approverJID, ApproverName: approverName, GroupJID: groupJID, Amount: amount, Status: slotRequestPending}
	s.data.SlotRequests[id] = req
	if err := s.saveLocked(); err != nil {
		delete(s.data.SlotRequests, id)
		s.data.NextSlotRequestID--
		return SlotCoinRequest{}, false
	}
	return *req, true
}

// PendingSlotCoinRequestsForApprover lists pending requests visible to this approver in the exact group.
func (s *SocialStore) PendingSlotCoinRequestsForApprover(approverJID, groupJID string) []SlotCoinRequest {
	approver, err := types.ParseJID(approverJID)
	groupJID = canonicalSlotGroupJID(groupJID)
	if err != nil || approver.Server != types.DefaultUserServer || groupJID == "" {
		return nil
	}
	approverJID = approver.ToNonAD().String()
	s.mu.RLock()
	defer s.mu.RUnlock()
	var pending []SlotCoinRequest
	for _, req := range s.data.SlotRequests {
		if req != nil && req.Status == slotRequestPending && canonicalSlotUserJID(req.ApproverJID) == approverJID && canonicalSlotGroupJID(req.GroupJID) == groupJID {
			pending = append(pending, *req)
		}
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i].ID < pending[j].ID })
	return pending
}

// ApproveSlotCoinRequest only matches a unique amount from this approver in this group.
func (s *SocialStore) ApproveSlotCoinRequest(approverJID, groupJID string, amount int) (SlotCoinRequest, bool) {
	return s.approveSlotCoinRequest(approverJID, groupJID, func(req *SlotCoinRequest) bool { return req.Amount == amount })
}

func (s *SocialStore) ApproveSlotCoinRequestByID(approverJID, groupJID, requestID string) (SlotCoinRequest, bool) {
	return s.approveSlotCoinRequest(approverJID, groupJID, func(req *SlotCoinRequest) bool { return req.ID == requestID })
}

func (s *SocialStore) approveSlotCoinRequest(approverJID, groupJID string, matches func(*SlotCoinRequest) bool) (SlotCoinRequest, bool) {
	approver, err := types.ParseJID(approverJID)
	groupJID = canonicalSlotGroupJID(groupJID)
	if err != nil || approver.Server != types.DefaultUserServer || groupJID == "" {
		return SlotCoinRequest{}, false
	}
	approverJID = approver.ToNonAD().String()
	s.mu.Lock()
	defer s.mu.Unlock()
	var matched *SlotCoinRequest
	for _, req := range s.data.SlotRequests {
		if req == nil || req.Status != slotRequestPending || canonicalSlotUserJID(req.ApproverJID) != approverJID || canonicalSlotGroupJID(req.GroupJID) != groupJID || !matches(req) {
			continue
		}
		if matched != nil {
			return SlotCoinRequest{}, false
		}
		matched = req
	}
	if matched == nil {
		return SlotCoinRequest{}, false
	}
	to := s.data.Users[matched.RequesterJID]
	if to == nil || matched.Amount < 1 || to.Coins > int(^uint(0)>>1)-matched.Amount {
		return SlotCoinRequest{}, false
	}
	from := s.data.Users[approverJID]
	newProfile := from == nil
	if newProfile {
		from = &UserProfile{JID: approverJID, Name: matched.ApproverName, Coins: 200}
	}
	if from.Coins-matched.Amount < 10 {
		return SlotCoinRequest{}, false
	}
	oldFrom, oldTo, oldStatus := from.Coins, to.Coins, matched.Status
	from.Coins -= matched.Amount
	to.Coins += matched.Amount
	matched.Status = slotRequestApproved
	if newProfile {
		s.data.Users[approverJID] = from
	}
	if err := s.saveLocked(); err != nil {
		from.Coins, to.Coins, matched.Status = oldFrom, oldTo, oldStatus
		if newProfile {
			delete(s.data.Users, approverJID)
		}
		return SlotCoinRequest{}, false
	}
	return *matched, true
}
