import unittest
import inventory

SKILLS = """
                                Installed Skills
┏━━━━━━━━━━━━┳━━━━━━━━━━┳━━━━━━━━━┳━━━━━━━━━┳━━━━━━━━━━┓
┃ Name       ┃ Category ┃ Source  ┃ Trust   ┃ Status   ┃
┡━━━━━━━━━━━━╇━━━━━━━━━━╇━━━━━━━━━╇━━━━━━━━━╇━━━━━━━━━━┩
│ claude-code │ autonomous-ai-agents │ builtin │ builtin │ disabled │
│ hermes-agent │ autonomous-ai-agents │ builtin │ builtin │ enabled  │
└────────────┴──────────┴─────────┴─────────┴──────────┘
"""
MCP = """
  MCP Servers:

  Name             Transport                      Tools        Status
  ──────────────── ────────────────────────────── ──────────── ──────────
  home             /root/.hermes/installs/8a...   all          ✓ enabled
"""


class Parsing(unittest.TestCase):
    def test_skills_rows_only(self):
        rows = inventory.parse_skills(SKILLS)
        self.assertEqual([r["name"] for r in rows], ["claude-code", "hermes-agent"])
        self.assertEqual(rows[0]["status"], "disabled")
        self.assertEqual(rows[1]["category"], "autonomous-ai-agents")

    def test_mcp_rows(self):
        self.assertEqual(inventory.parse_mcp(MCP), [{"name": "home", "tools": "all", "status": "enabled"}])

    def test_plugins_json_and_garbage(self):
        rows = inventory.parse_plugins('[{"name":"homeassistant","status":"enabled","version":"2.0.1","source":"user","description":"x"},{"nope":1}]')
        self.assertEqual([r["name"] for r in rows], ["homeassistant"])
        self.assertEqual(inventory.parse_plugins("not json"), [])


if __name__ == "__main__":
    unittest.main()
