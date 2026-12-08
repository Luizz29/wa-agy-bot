import json
import os
import socket
import subprocess
import tempfile
import threading
import unittest
from unittest.mock import patch

from monitor import server


class StatusParsingTests(unittest.TestCase):
    def test_status_parses_systemd_properties_without_exposing_other_fields(self):
        got = server.parse_status("ActiveState=active\nSubState=running\nMainPID=123\nActiveEnterTimestamp=Tue 2026-11-24 11:00:00 CST\n")
        self.assertEqual(got["state"], "active")
        self.assertEqual(got["substate"], "running")
        self.assertEqual(got["pid"], 123)
        self.assertEqual(got["since"], "Tue 2026-11-24 11:00:00 CST")
        self.assertNotIn("Environment", got)


class ActionTests(unittest.TestCase):
    @patch("monitor.server.subprocess.run")
    def test_stop_uses_fixed_allowlisted_systemctl_arguments(self, run):
        server.run_action("stop")
        run.assert_called_once_with(
            ["/usr/bin/sudo", "-n", "/usr/bin/systemctl", "stop", "wa-agy-bot.service"],
            check=True, capture_output=True, text=True, timeout=15,
        )

    @patch("monitor.server.subprocess.run")
    def test_unrecognized_action_is_rejected_without_running_command(self, run):
        with self.assertRaises(ValueError):
            server.run_action("restart; id")
        run.assert_not_called()


class LogPrivacyTests(unittest.TestCase):
    def test_operational_log_is_reduced_to_safe_event_label(self):
        self.assertEqual(server.safe_log_event("[WhatsApp] Connected and ready to receive messages!"), "WhatsApp tersambung")

    def test_chat_content_is_never_returned_as_an_event(self):
        self.assertIsNone(server.safe_log_event("pesan pribadi rahasia dari chat"))

    def test_error_log_is_generic_and_does_not_echo_message(self):
        self.assertEqual(server.safe_log_event("ERROR: pesan rahasia: nomor 6280000"), "Layanan melaporkan kendala")


class OriginTests(unittest.TestCase):
    def test_exact_dashboard_origin_is_allowed(self):
        self.assertTrue(server.valid_request_source(
            "https://wa.luizz.my.id", None, None, None,
        ))

    def test_null_origin_from_same_origin_browser_navigation_is_allowed(self):
        self.assertTrue(server.valid_request_source(
            "null", "same-origin", "wa.luizz.my.id", "https",
        ))

    def test_null_origin_without_trusted_proxy_context_is_rejected(self):
        self.assertFalse(server.valid_request_source(
            "null", "cross-site", "wa.luizz.my.id", "https",
        ))
        self.assertFalse(server.valid_request_source(
            None, "same-origin", "attacker.example", "https",
        ))

    def test_foreign_origin_is_rejected_even_with_same_origin_metadata(self):
        self.assertFalse(server.valid_request_source(
            "https://attacker.example", "same-origin", "wa.luizz.my.id", "https",
        ))


class ContentTypeTests(unittest.TestCase):
    def test_exact_media_type_accepts_parameters(self):
        self.assertTrue(server.media_type_matches("application/json; charset=utf-8", "application/json"))

    def test_media_type_prefixes_are_rejected(self):
        self.assertFalse(server.media_type_matches("application/json-patch+json", "application/json"))
        self.assertFalse(server.media_type_matches("application/x-www-form-urlencoded-extra", "application/x-www-form-urlencoded"))


class FeatureToggleTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.catalog = os.path.join(self.tmp.name, "catalog.json")
        self.flags = os.path.join(self.tmp.name, "flags.json")
        with open(self.catalog, "w", encoding="utf-8") as f:
            json.dump([
                {"name": "ping", "aliases": [], "category": "Core", "usage": "!ping", "description": "Cek bot", "admin_only": False},
                {"name": "play", "aliases": ["music"], "category": "Media", "usage": "!play <judul>", "description": "Putar musik", "admin_only": False},
            ], f)

    def tearDown(self):
        self.tmp.cleanup()

    def test_snapshot_defaults_all_catalog_commands_to_enabled(self):
        got = server.feature_snapshot(self.catalog, self.flags)
        self.assertEqual([item["name"] for item in got], ["ping", "play"])
        self.assertTrue(all(item["enabled"] for item in got))

    def test_toggle_persists_disabled_primary_command(self):
        server.set_feature_enabled("play", False, self.catalog, self.flags)
        got = server.feature_snapshot(self.catalog, self.flags)
        states = {item["name"]: item["enabled"] for item in got}
        self.assertFalse(states["play"])
        self.assertTrue(states["ping"])

        server.set_feature_enabled("play", True, self.catalog, self.flags)
        states = {item["name"]: item["enabled"] for item in server.feature_snapshot(self.catalog, self.flags)}
        self.assertTrue(states["play"])

    def test_unknown_command_is_rejected(self):
        with self.assertRaises(ValueError):
            server.set_feature_enabled("../../etc/passwd", False, self.catalog, self.flags)

    def test_schema_invalid_flags_are_rejected_without_rewrite(self):
        documents = [
            {},
            None,
            {"disable": ["play"]},
            {"disabled": "play"},
            {"disabled": ["play"], "extra": True},
        ]
        for document in documents:
            with self.subTest(document=document):
                raw = json.dumps(document)
                with open(self.flags, "w", encoding="utf-8") as f:
                    f.write(raw)
                with self.assertRaises(ValueError):
                    server.feature_snapshot(self.catalog, self.flags)
                with self.assertRaises(ValueError):
                    server.set_feature_enabled("play", True, self.catalog, self.flags)
                with open(self.flags, encoding="utf-8") as f:
                    self.assertEqual(f.read(), raw)


class SlotConfigTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.path = os.path.join(self.tmp.name, "slots_config.json")
        with open(self.path, "w", encoding="utf-8") as f:
            json.dump({"cost_per_bid": 20, "multipliers": [1, 2, 4, 8], "all_in": True}, f)

    def tearDown(self):
        self.tmp.cleanup()

    def test_load_and_save_slot_config(self):
        self.assertEqual(server.load_slots_config(self.path)["cost_per_bid"], 20)
        self.assertFalse(server.load_slots_config(self.path)["prank_enabled"])
        self.assertFalse(server.load_slots_config(self.path)["hama_sticker_enabled"])
        saved = server.set_slots_config({
            "cost_per_bid": 75,
            "multipliers": [8, 2, 4],
            "all_in": False,
            "prank_enabled": True,
            "hama_sticker_enabled": True,
        }, self.path)
        self.assertEqual(saved, {"cost_per_bid": 75, "multipliers": [2, 4, 8], "all_in": False, "prank_enabled": True, "hama_sticker_enabled": True})
        self.assertEqual(server.load_slots_config(self.path), saved)

    def test_invalid_slot_config_is_rejected_without_rewrite(self):
        invalid = [
            {"cost_per_bid": 0, "multipliers": [1], "all_in": True},
            {"cost_per_bid": True, "multipliers": [1], "all_in": True},
            {"cost_per_bid": 20, "multipliers": [3], "all_in": True},
            {"cost_per_bid": 20, "multipliers": [2, 2], "all_in": True},
            {"cost_per_bid": 20, "multipliers": [], "all_in": False},
            {"cost_per_bid": 20, "multipliers": [1], "all_in": True, "extra": 1},
            {"cost_per_bid": 20, "multipliers": [1], "all_in": True, "prank_enabled": "yes"},
            {"cost_per_bid": 20, "multipliers": [1], "all_in": True, "hama_sticker_enabled": "yes"},
        ]
        with open(self.path, encoding="utf-8") as f:
            original = f.read()
        for payload in invalid:
            with self.subTest(payload=payload):
                with self.assertRaises(ValueError):
                    server.set_slots_config(payload, self.path)
                with open(self.path, encoding="utf-8") as f:
                    self.assertEqual(f.read(), original)


class CoinInjectionTests(unittest.TestCase):
    def test_phone_and_amount_validation(self):
        with tempfile.TemporaryDirectory(dir=os.environ.get("TMPDIR")) as tmp:
            path = os.path.join(tmp, "c.sock")
            for phone, amount in [("bad", 2), ("628123456789", True), ("628123456789", 0), ("628123456789", 1000001)]:
                with self.subTest(phone=phone, amount=amount), self.assertRaises(ValueError):
                    server.run_coin_injection(phone, amount, path)

    def test_injection_uses_ipc_and_returns_committed_balance(self):
        with tempfile.TemporaryDirectory(dir=os.environ.get("TMPDIR")) as tmp:
            path = os.path.join(tmp, "c.sock")
            listener = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
            listener.bind(path)
            listener.listen(1)
            def serve_once():
                conn, _ = listener.accept()
                with conn:
                    chunks = []
                    while True:
                        chunk = conn.recv(1024)
                        if not chunk: break
                        chunks.append(chunk)
                    self.assertEqual(json.loads(b"".join(chunks)), {"phone": "628123456789", "amount": 50})
                    conn.sendall(b'{"coins":650}')
                listener.close()
            thread = threading.Thread(target=serve_once)
            thread.start()
            self.assertEqual(server.run_coin_injection("628123456789", 50, path), 650)
            thread.join(timeout=2)
            self.assertFalse(thread.is_alive())


if __name__ == "__main__":
    unittest.main()
