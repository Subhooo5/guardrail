-- Task 2: spend caps.
--
-- Money is stored in integer cents everywhere. A float would make budget
-- arithmetic approximate, and an enforcement boundary that is approximate is
-- not an enforcement boundary.

-- 0 means no budget has been granted yet, not "unlimited": an agent with a zero
-- cap is denied any action carrying a nonzero amount. That falls out of the cap
-- comparison itself rather than needing a special case.
ALTER TABLE agent_policies
    ADD COLUMN IF NOT EXISTS spend_cap_cents bigint NOT NULL DEFAULT 0;

-- Spend context on the audit trail. Nullable because most actions carry no
-- amount at all (read_balance and friends), and a denial from the permission
-- model never reaches the spend check — so "no value" is meaningfully different
-- from "zero".
ALTER TABLE audit_log
    ADD COLUMN IF NOT EXISTS amount_cents bigint,
    ADD COLUMN IF NOT EXISTS spend_cap_cents bigint,
    ADD COLUMN IF NOT EXISTS spent_after_cents bigint;
