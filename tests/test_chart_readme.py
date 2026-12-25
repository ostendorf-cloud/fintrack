# SPDX-License-Identifier: Elastic-2.0
"""Test of the README of the chart, which helm-docs writes from the values."""

import unittest
from pathlib import Path

README = Path(__file__).resolve().parent.parent / "charts" / "fintrack" / "README.md"


class Values(unittest.TestCase):
    def test_every_value_has_a_description(self) -> None:
        # helm-docs drops a description that holds " --", and chart-docs does not notice.
        table = README.read_text(encoding="utf-8").partition("\n## Values\n")[2]
        rows = [line for line in table.splitlines() if line.startswith("| ")]
        cells = [[cell.strip() for cell in row.strip("|").split(" | ")] for row in rows[1:]]
        self.assertTrue(cells)
        self.assertEqual([row[0] for row in cells if not row[-1].strip(" |")], [])


if __name__ == "__main__":
    unittest.main()
