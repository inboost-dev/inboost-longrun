"""Verbose-logging test suite demonstrating InBoost L0 Test Crusher on a real failing test."""

import logging
import os
import sys
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from sample_service import (
    AuditFormatter,
    BillingLedger,
    LedgerEntry,
    QuotaPolicy,
    RateTable,
    build_default_ledger,
    summarize_accounts,
)

logging.basicConfig(
    level=logging.DEBUG,
    format="%(asctime)s [%(levelname)s] %(name)s: %(message)s",
)
log = logging.getLogger("billing.tests")


class TestQuotaPolicy(unittest.TestCase):
    def test_thresholds_and_remaining(self) -> None:
        policy = QuotaPolicy(soft_limit=100.0, hard_limit=200.0)
        for used in (0.0, 50.0, 100.0, 150.0, 200.0, 240.0):
            log.debug(
                "quota_check used=%.1f soft=%s hard=%s remaining=%.1f",
                used,
                policy.is_soft_exceeded(used),
                policy.is_hard_exceeded(used),
                policy.remaining(used),
            )
        self.assertFalse(policy.is_soft_exceeded(99.9))
        self.assertTrue(policy.is_soft_exceeded(100.0))
        self.assertTrue(policy.is_hard_exceeded(200.0))
        self.assertEqual(policy.remaining(240.0), 0.0)

    def test_invalid_limits_rejected(self) -> None:
        with self.assertRaises(ValueError):
            QuotaPolicy(soft_limit=-1.0, hard_limit=10.0)
        with self.assertRaises(ValueError):
            QuotaPolicy(soft_limit=50.0, hard_limit=10.0)
        log.debug("validated invalid QuotaPolicy constructor guards")


class TestRateTable(unittest.TestCase):
    def test_default_and_custom_rates(self) -> None:
        table = RateTable()
        for cat in ("compute", "storage", "egress", "unknown"):
            log.debug("rate_lookup category=%s rate=%.4f", cat, table.get_rate(cat))
        self.assertAlmostEqual(table.get_rate("compute"), 0.02)
        self.assertAlmostEqual(table.get_rate("unknown"), 0.0)
        table.set_rate("gpu", 0.15)
        log.debug("rate_updated category=gpu rate=%.4f", table.get_rate("gpu"))
        self.assertAlmostEqual(table.get_rate("gpu"), 0.15)

    def test_negative_rate_rejected(self) -> None:
        table = RateTable()
        with self.assertRaises(ValueError):
            table.set_rate("compute", -0.5)
        log.debug("validated negative RateTable.set_rate guard")


class TestAuditFormatter(unittest.TestCase):
    def test_batch_formatting(self) -> None:
        entries = [
            LedgerEntry(account_id=f"acct-{i}", units=float(i * 10), category="compute", metadata={"job": f"job-{i}"})
            for i in range(1, 25)
        ]
        lines = AuditFormatter().format_batch(entries)
        for line in lines:
            log.debug("audit_emit %s", line)
        self.assertEqual(len(lines), 24)
        self.assertEqual(lines[0], "acct-1:compute=10.00")


class TestBillingLedger(unittest.TestCase):
    def setUp(self) -> None:
        self.ledger = build_default_ledger()
        for i in range(1, 18):
            entry = LedgerEntry(account_id=f"acct-{(i % 4) + 1}", units=float(i * 5), category="compute")
            self.ledger.record(entry)
            log.debug("ledger_seed account=%s units=%.1f category=%s", entry.account_id, entry.units, entry.category)

    def test_record_and_total(self) -> None:
        self.ledger.record(LedgerEntry(account_id="acct-9", units=25.0))
        self.ledger.record(LedgerEntry(account_id="acct-9", units=15.0))
        total = self.ledger.total_units("acct-9")
        log.debug("total_units account=acct-9 total=%.1f summary=%s", total, summarize_accounts(self.ledger))
        self.assertEqual(total, 40.0)
        self.assertEqual(summarize_accounts(self.ledger)["acct-9"], "OK")

    def test_cost_calculation(self) -> None:
        self.ledger.record(LedgerEntry(account_id="acct-cost", units=100.0, category="compute"))
        cost = self.ledger.total_cost("acct-cost")
        log.debug("total_cost account=acct-cost cost=%.2f", cost)
        self.assertAlmostEqual(cost, 2.0)

    def test_max_entry_and_counts(self) -> None:
        top = self.ledger.max_entry("acct-2")
        log.debug("max_entry account=acct-2 top=%s count=%d", top, self.ledger.count("acct-2"))
        self.assertIsNotNone(top)
        self.assertGreater(self.ledger.count(), 0)

    def test_account_status_transitions(self) -> None:
        self.ledger.record(LedgerEntry(account_id="acct-warn", units=120.0))
        self.ledger.record(LedgerEntry(account_id="acct-hard", units=220.0))
        for acct in ("acct-1", "acct-warn", "acct-hard"):
            log.debug("account_status account=%s status=%s", acct, self.ledger.check_account_status(acct))
        self.assertEqual(self.ledger.check_account_status("acct-warn"), "WARN")
        self.assertEqual(self.ledger.check_account_status("acct-hard"), "BLOCKED")

    def test_clear_account(self) -> None:
        removed = self.ledger.clear_account("acct-1")
        log.debug("cleared account=acct-1 removed=%d remaining_accounts=%s", removed, self.ledger.account_ids())
        self.assertGreater(removed, 0)
        self.assertEqual(self.ledger.count("acct-1"), 0)

    def test_negative_units_rejected(self) -> None:
        with self.assertRaises(ValueError):
            self.ledger.record(LedgerEntry(account_id="acct-1", units=-5.0))
        log.debug("validated negative LedgerEntry.units guard")

    def test_empty_average_returns_zero(self) -> None:
        empty = BillingLedger(QuotaPolicy(10.0, 20.0))
        log.debug("checking average_units on empty account=missing")
        self.assertEqual(empty.average_units("missing"), 0.0)


if __name__ == "__main__":
    unittest.main(verbosity=2)
