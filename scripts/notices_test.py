"""Check scope and integrity gates separately from the generated diff."""
import json
from pathlib import Path
import tempfile
import unittest

import notices as n


class LicenseInventory(unittest.TestCase):
    def test_reject_new_code_or_missing_license(self):
        record = {"version": "v1.0.0", "licenses": ["MIT"], "usage": "direct", "sum": "h1:fixture"}
        module = {"Path": "example.org/test", "Version": record["version"], "Sum": record["sum"]}
        with tempfile.TemporaryDirectory() as root:
            root = Path(root)
            with self.assertRaises(ValueError):
                n.verify_module(record, module, "direct", root)
            (root / "LICENSE").write_text("Permission is hereby granted, free of charge", encoding="utf-8")
            n.verify_module(record, module, "direct", root)
            for changes in ({"Version": "v1.0.1"}, {"Replace": {"Path": "."}}, {"Sum": "h1:other"}, {"Sum": ""}):
                with self.subTest(changes=changes), self.assertRaises(ValueError):
                    n.verify_module(record, module | changes, "direct", root)
            with self.assertRaises(ValueError):
                n.verify_module(record, module, "indirect", root)
            with self.assertRaises(ValueError):
                n.verify_graph({}, {module["Path"]: module}, set(), False)

    def test_unlicensed_archive_cannot_become_runtime_code(self):
        record = json.loads(n.read(n.ROOT / "scripts/license-review.json"))[n.EXCEPTION]
        self.assertEqual(record["usage"], "graph-only")
        module = {"Path": n.EXCEPTION, "Version": record["version"], "Sum": record["sum"]}
        with tempfile.TemporaryDirectory() as root:
            n.verify_module(record, module, "graph-only", Path(root))
            with self.assertRaises(ValueError):
                n.verify_module(record | {"usage": "indirect"}, module, "indirect", Path(root))

    def test_inventory_covers_every_reference(self):
        inventory = json.loads(n.read(n.ASSETS / "sbom.json"))
        refs = {c["bom-ref"] for c in inventory["components"]} | {n.APP}
        edges = {node["ref"]: set(node["dependsOn"]) for node in inventory["dependencies"]}
        self.assertEqual(len(refs), len(inventory["components"]) + 1)
        self.assertEqual(refs, set(edges))
        self.assertEqual(refs, set().union(*edges.values()) | {n.APP})
        seen = set()
        pending = [n.APP]
        while pending:
            name = pending.pop()
            if name not in seen:
                seen.add(name)
                pending.extend(edges[name])
        self.assertEqual(refs, seen)
        by_name = {c["name"]: c for c in inventory["components"]}
        self.assertNotIn(n.EXCEPTION, by_name)
        for name in (n.KEYRING, n.GAX):
            self.assertIn({"license": {"id": "Apache-2.0"}}, by_name[name]["licenses"])
        notes = n.read(n.ASSETS / "notices.txt")
        for text in ("Sun Microsystems", "fiat-crypto", "keyring_darwin.go", "src/runtime/memmove_amd64.s",
                     "apierror/internal/proto/error.pb.go", "SPDX-License-Identifier: MIT OR Apache-2.0 WITH LLVM-exception"):
            self.assertIn(text, notes)


if __name__ == "__main__":
    unittest.main()
