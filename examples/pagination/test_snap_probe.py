"""The snap probe's check against driver.DestinationOffset (synthetic reports)."""

import unittest

import snap_probe


def report(intervals, matched=44, checked=44):
    return dict(law=dict(paper_height_pt=596, checked=checked, matched=matched),
                offsets=dict(cli=intervals, driver=intervals), offsets_equal=True,
                destinations_equal=dict(differ=0), tops_equal=dict(targets=51, equal=51, on_grid=51),
                exported_script_equal=True)


def interval(page, lo_512):
    return dict(page=page, set=0, lo=lo_512 / 512, hi=(lo_512 + 1) / 512, lo_512=lo_512, hi_512=lo_512 + 1)


class CheckTest(unittest.TestCase):
    def test_law_holds(self):
        # A5 on 596 pt paper: 0 up to page 5, 1/512 px at 6 to 10, 2/512 at 11 to 20.
        r = report([interval(5, 0), interval(6, 1), interval(10, 1), interval(11, 2), interval(20, 2)])
        self.assertEqual(snap_probe.verdict(r), dict(passed=True, probed_pages=5, outside_range_pages=0, failures=[]))

    def test_moved_step_fails(self):
        r = report([interval(5, 1)])
        v = snap_probe.verdict(r)
        self.assertFalse(v["passed"])
        self.assertIn("page 5", v["failures"][0])

    def test_unpinned_interval_fails(self):
        wide = dict(page=6, set=0, lo=0, hi=4 / 512, lo_512=0, hi_512=4)
        self.assertFalse(snap_probe.verdict(report([wide]))["passed"])

    def test_law_mismatch_and_no_probes_fail(self):
        self.assertFalse(snap_probe.verdict(report([interval(6, 1)], matched=43))["passed"])
        self.assertFalse(snap_probe.verdict(report([]))["passed"])


if __name__ == "__main__":
    unittest.main()


class RangeTest(unittest.TestCase):
    def test_steps_on_the_rounded_pitch(self):
        # A5 on 596 pt paper: 794.67 px, rounded up to 795.
        self.assertEqual(snap_probe.destination_offset(1318, 596) * 512, 128)
        self.assertEqual(snap_probe.destination_offset(1319, 596) * 512, 255)
        self.assertEqual(snap_probe.destination_offset(2636, 596) * 512, 255)
        self.assertIsNone(snap_probe.destination_offset(2637, 596))  # its end reaches 2^21 px
        self.assertEqual(snap_probe.destination_offset(1213, 648) * 512, 128)
        self.assertEqual(snap_probe.destination_offset(1214, 648) * 512, 255)
        self.assertIsNone(snap_probe.destination_offset(2427, 648))

    def test_pages_outside_the_range_are_reported_not_checked(self):
        r = report([interval(2636, 255), dict(page=2637, set=0, lo=-1, hi=-1 + 1 / 512, lo_512=-512, hi_512=-511)])
        r["law"]["paper_height_pt"] = 596
        v = snap_probe.verdict(r)
        self.assertTrue(v["passed"], v)
        self.assertEqual((v["probed_pages"], v["outside_range_pages"]), (1, 1))
