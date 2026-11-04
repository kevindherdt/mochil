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


CATALOG = """
┃ Name        ┃ Category ┃ Tier      ┃ Description        ┃ Pinned   ┃ Capabilities ┃
│ homeassistant │ platform │ official  │ Home Assistant ... │ 2.0.1 @ 4d │ 4 tools, 1 env │
│ shady       │ tools    │ community │ Does things        │ 0.1 @ ab   │ 20 tools │
│ needs Hermes >=0.21.3,<0.22 │ │ │ │ │ │
"""


class Catalog(unittest.TestCase):
    def test_rows_and_installable_tiers(self):
        rows = inventory.parse_catalog(CATALOG)
        self.assertEqual([r["name"] for r in rows], ["homeassistant", "shady"])
        self.assertTrue(rows[0]["installable"])
        self.assertFalse(rows[1]["installable"])
        self.assertEqual(rows[0]["capabilities"], "4 tools, 1 env")

    def test_community_plugins_and_odd_names_are_refused(self):
        inventory._catalog.update(at=9e12, rows=inventory.parse_catalog(CATALOG))
        self.assertFalse(inventory.install("hermes", "companion", "plugin", "shady")[0])
        self.assertFalse(inventory.install("hermes", "companion", "plugin", "x; rm -rf /")[0])
        self.assertFalse(inventory.install("hermes", "companion", "plugin", "https://evil/x.git")[0])
        self.assertFalse(inventory.install("hermes", "companion", "other", "homeassistant")[0])


if __name__ == "__main__":
    unittest.main()
