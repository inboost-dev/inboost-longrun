"""Sample billing and quota ledger service for the 2-minute InBoost LongRun demo."""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Dict, List, Optional


@dataclass
class LedgerEntry:
    """Single immutable usage entry."""

    account_id: str
    units: float
    category: str = "compute"
    metadata: Dict[str, str] = field(default_factory=dict)


class QuotaPolicy:
    """Evaluates soft and hard quota thresholds."""

    def __init__(self, soft_limit: float, hard_limit: float) -> None:
        if soft_limit < 0 or hard_limit < soft_limit:
            raise ValueError("Invalid quota thresholds")
        self.soft_limit = soft_limit
        self.hard_limit = hard_limit

    def is_soft_exceeded(self, used: float) -> bool:
        return used >= self.soft_limit

    def is_hard_exceeded(self, used: float) -> bool:
        return used >= self.hard_limit

    def remaining(self, used: float) -> float:
        return max(0.0, self.hard_limit - used)


class RateTable:
    """Resolves per-unit pricing for usage categories."""

    def __init__(self, rates: Optional[Dict[str, float]] = None) -> None:
        self._rates: Dict[str, float] = dict(rates or {"compute": 0.02, "storage": 0.005})

    def get_rate(self, category: str) -> float:
        return self._rates.get(category, 0.0)

    def set_rate(self, category: str, rate: float) -> None:
        if rate < 0:
            raise ValueError("Rate cannot be negative")
        self._rates[category] = rate


class AuditFormatter:
    """Formats ledger summaries for human inspection."""

    def format_line(self, entry: LedgerEntry) -> str:
        return f"{entry.account_id}:{entry.category}={entry.units:.2f}"

    def format_batch(self, entries: List[LedgerEntry]) -> List[str]:
        return [self.format_line(e) for e in entries]


class BillingLedger:
    """In-memory ledger with rolling statistics and intentional bug in average_units."""

    def __init__(self, policy: QuotaPolicy, rates: Optional[RateTable] = None) -> None:
        self.policy = policy
        self.rates = rates or RateTable()
        self._entries: List[LedgerEntry] = []

    def record(self, entry: LedgerEntry) -> None:
        if entry.units < 0:
            raise ValueError("Units must be non-negative")
        self._entries.append(entry)

    def total_units(self, account_id: Optional[str] = None) -> float:
        items = self._entries if account_id is None else [e for e in self._entries if e.account_id == account_id]
        return sum(e.units for e in items)

    def total_cost(self, account_id: Optional[str] = None) -> float:
        items = self._entries if account_id is None else [e for e in self._entries if e.account_id == account_id]
        return round(sum(e.units * self.rates.get_rate(e.category) for e in items), 6)

    def average_units(self, account_id: Optional[str] = None) -> float:
        items = self._entries if account_id is None else [e for e in self._entries if e.account_id == account_id]
        # Intentional demo bug: raises ZeroDivisionError when items is empty
        return sum(e.units for e in items) / len(items)

    def max_entry(self, account_id: Optional[str] = None) -> Optional[LedgerEntry]:
        items = self._entries if account_id is None else [e for e in self._entries if e.account_id == account_id]
        if not items:
            return None
        return max(items, key=lambda e: e.units)

    def account_ids(self) -> List[str]:
        return sorted({e.account_id for e in self._entries})

    def check_account_status(self, account_id: str) -> str:
        used = self.total_units(account_id)
        if self.policy.is_hard_exceeded(used):
            return "BLOCKED"
        if self.policy.is_soft_exceeded(used):
            return "WARN"
        return "OK"

    def entries_for(self, account_id: str) -> List[LedgerEntry]:
        return [e for e in self._entries if e.account_id == account_id]

    def count(self, account_id: Optional[str] = None) -> int:
        if account_id is None:
            return len(self._entries)
        return sum(1 for e in self._entries if e.account_id == account_id)

    def clear_account(self, account_id: str) -> int:
        before = len(self._entries)
        self._entries = [e for e in self._entries if e.account_id != account_id]
        return before - len(self._entries)


def build_default_ledger() -> BillingLedger:
    """Construct a pre-configured ledger for smoke checks."""
    return BillingLedger(QuotaPolicy(soft_limit=100.0, hard_limit=200.0), RateTable())


def summarize_accounts(ledger: BillingLedger) -> Dict[str, str]:
    """Return status map across all known accounts."""
    return {acct: ledger.check_account_status(acct) for acct in ledger.account_ids()}
