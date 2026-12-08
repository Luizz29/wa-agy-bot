package bot

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeFeatureFlags(t *testing.T, path string, disabled []string) {
	t.Helper()
	if disabled == nil {
		disabled = []string{}
	}
	raw, err := json.Marshal(map[string]any{"disabled": disabled})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o660); err != nil {
		t.Fatal(err)
	}
}

func TestFeatureStoreDefaultsToEnabledAndReloadsChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "feature_flags.json")
	store := NewFeatureStore(path)

	if !store.Enabled("play") {
		t.Fatal("missing flags file should leave commands enabled")
	}

	writeFeatureFlags(t, path, []string{"play"})
	if store.Enabled("play") {
		t.Fatal("disabled command should be blocked without restarting the bot")
	}
	if !store.Enabled("ping") {
		t.Fatal("commands absent from disabled list should remain enabled")
	}

	writeFeatureFlags(t, path, nil)
	if !store.Enabled("play") {
		t.Fatal("re-enabled command should be available without restarting the bot")
	}
}

func TestFeatureStoreKeepsLastGoodStateWhenFlagsBecomeInvalid(t *testing.T) {
	invalidDocuments := map[string]string{
		"broken syntax":    "{broken",
		"missing field":    `{}`,
		"null document":    `null`,
		"null list":        `{"disabled":null}`,
		"wrong field":      `{"disable":["play"]}`,
		"wrong value type": `{"disabled":"play"}`,
		"extra field":      `{"disabled":["play"],"extra":true}`,
	}
	for name, document := range invalidDocuments {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "feature_flags.json")
			writeFeatureFlags(t, path, []string{"play"})
			store := NewFeatureStore(path)
			if store.Enabled("play") {
				t.Fatal("play should start disabled")
			}

			if err := os.WriteFile(path, []byte(document), 0o660); err != nil {
				t.Fatal(err)
			}
			if store.Enabled("play") {
				t.Fatal("invalid update must not silently re-enable a disabled command")
			}
			if !store.Enabled("ping") {
				t.Fatal("last known enabled commands should remain enabled")
			}

			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if store.Enabled("play") {
				t.Fatal("deleted flags file must retain the last successfully loaded state")
			}
		})
	}
}

func TestFeatureStoreFailsClosedWhenExistingFlagsAreInvalidAtStartup(t *testing.T) {
	for name, document := range map[string]string{
		"broken syntax":    "not-json",
		"missing field":    `{}`,
		"null document":    `null`,
		"null list":        `{"disabled":null}`,
		"wrong field":      `{"disable":[]}`,
		"wrong value type": `{"disabled":"play"}`,
		"extra field":      `{"disabled":[],"extra":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "feature_flags.json")
			if err := os.WriteFile(path, []byte(document), 0o660); err != nil {
				t.Fatal(err)
			}
			store := NewFeatureStore(path)
			if store.Enabled("ping") {
				t.Fatal("an invalid existing flags file at startup must fail closed")
			}
		})
	}
}

func TestRegisterCommandRejectsPrimaryAndAliasCollisions(t *testing.T) {
	tests := []struct {
		name   string
		first  Command
		second Command
	}{
		{
			name:   "alias collides with existing primary",
			first:  Command{Name: "play"},
			second: Command{Name: "move", Aliases: []string{"play"}},
		},
		{
			name:   "primary collides with existing alias",
			first:  Command{Name: "hype", Aliases: []string{"compliment"}},
			second: Command{Name: "compliment"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := NewRouter(nil, nil, nil, nil)
			r.RegisterCommand(tt.first)
			defer func() {
				if recover() == nil {
					t.Fatal("expected command-token collision to panic during startup")
				}
			}()
			r.RegisterCommand(tt.second)
		})
	}
}

func TestRouterFeatureGateUsesPrimaryCommandForAliases(t *testing.T) {
	path := filepath.Join(t.TempDir(), "feature_flags.json")
	writeFeatureFlags(t, path, []string{"play"})

	r := NewRouter(nil, nil, nil, nil)
	r.SetFeatureStore(NewFeatureStore(path))
	r.RegisterCommand(Command{Name: "play", Aliases: []string{"music", "song"}})
	r.RegisterCommand(Command{Name: "ping"})

	if _, ok := r.lookupEnabledCommand("music"); ok {
		t.Fatal("disabling the primary command must also disable aliases")
	}
	if _, ok := r.lookupEnabledCommand("ping"); !ok {
		t.Fatal("enabled command should still resolve")
	}

	cmds := r.Commands()
	if len(cmds) != 1 || cmds[0].Name != "ping" {
		t.Fatalf("help-visible commands = %#v, want only ping", cmds)
	}
	all := r.AllCommands()
	if len(all) != 2 {
		t.Fatalf("catalog commands = %d, want 2", len(all))
	}
}

func TestWriteFeatureCatalogIncludesCommandMetadata(t *testing.T) {
	path := filepath.Join(t.TempDir(), "feature_catalog.json")
	commands := []*Command{{
		Name: "play", Aliases: []string{"music"}, Category: "Media",
		Usage: "!play <judul>", Description: "Putar musik", AdminOnly: false,
	}}
	if err := WriteFeatureCatalog(path, commands); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got []FeatureCatalogEntry
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "play" || got[0].Usage != "!play <judul>" {
		t.Fatalf("unexpected catalog: %#v", got)
	}
}
