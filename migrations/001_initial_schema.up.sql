-- InvoiceAI (Invoya) initial schema

CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- Enums
CREATE TYPE invoice_status AS ENUM (
    'draft',
    'confirmed',
    'sent',
    'viewed',
    'paid',
    'overdue',
    'cancelled'
);

CREATE TYPE gst_type AS ENUM ('intra_state', 'inter_state', 'exempt');

CREATE TYPE reminder_type AS ENUM ('d3', 'd7', 'd14', 'manual');

CREATE TYPE plan_type AS ENUM ('free', 'starter', 'pro');

CREATE TYPE conversation_state AS ENUM (
    'idle',
    'parsing',
    'confirming',
    'editing',
    'confirmed',
    'complete',
    'error'
);

-- Owners (business users)
CREATE TABLE owners (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    phone TEXT UNIQUE NOT NULL,
    business_name TEXT NOT NULL DEFAULT '',
    gstin TEXT,
    address TEXT NOT NULL DEFAULT '',
    state_code TEXT,
    logo_url TEXT,
    bank_name TEXT,
    bank_account_number TEXT,
    bank_ifsc TEXT,
    plan plan_type NOT NULL DEFAULT 'free',
    invoice_counter INT NOT NULL DEFAULT 0,
    invoice_year INT NOT NULL DEFAULT EXTRACT(YEAR FROM NOW()),
    onboarding_complete BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_owners_phone ON owners(phone);

-- Customers
CREATE TABLE customers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    phone TEXT,
    email TEXT,
    gstin TEXT,
    state_code TEXT,
    address TEXT,
    total_invoiced NUMERIC(12,2) NOT NULL DEFAULT 0,
    total_outstanding NUMERIC(12,2) NOT NULL DEFAULT 0,
    last_invoice_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_customers_owner ON customers(owner_id);
CREATE UNIQUE INDEX idx_customers_owner_phone ON customers(owner_id, phone) WHERE phone IS NOT NULL;
CREATE INDEX idx_customers_owner_name ON customers(owner_id, lower(name));

-- Invoices
CREATE TABLE invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    customer_id UUID NOT NULL REFERENCES customers(id),
    invoice_number TEXT NOT NULL,
    status invoice_status NOT NULL DEFAULT 'draft',
    gst_type gst_type NOT NULL DEFAULT 'intra_state',
    subtotal NUMERIC(12,2) NOT NULL DEFAULT 0,
    cgst_total NUMERIC(12,2) NOT NULL DEFAULT 0,
    sgst_total NUMERIC(12,2) NOT NULL DEFAULT 0,
    igst_total NUMERIC(12,2) NOT NULL DEFAULT 0,
    total NUMERIC(12,2) NOT NULL DEFAULT 0,
    amount_in_words TEXT,
    pdf_url TEXT,
    payment_link_id TEXT,
    payment_link_url TEXT,
    due_date DATE,
    notes TEXT,
    reminders_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    issued_at TIMESTAMPTZ,
    paid_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_invoices_number ON invoices(owner_id, invoice_number);
CREATE INDEX idx_invoices_owner_status ON invoices(owner_id, status);
CREATE INDEX idx_invoices_customer ON invoices(customer_id);
CREATE INDEX idx_invoices_due_date ON invoices(due_date) WHERE status IN ('sent', 'overdue');
CREATE INDEX idx_invoices_paid_at ON invoices(paid_at) WHERE paid_at IS NOT NULL;

-- Line items
CREATE TABLE line_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_id UUID NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    description TEXT NOT NULL,
    hsn_code TEXT,
    quantity NUMERIC(10,3) NOT NULL,
    unit_price NUMERIC(12,2) NOT NULL,
    gst_rate NUMERIC(4,2) NOT NULL DEFAULT 0,
    gst_amount NUMERIC(12,2) NOT NULL DEFAULT 0,
    total NUMERIC(12,2) NOT NULL DEFAULT 0,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_line_items_invoice ON line_items(invoice_id);

-- Payments
CREATE TABLE payments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_id UUID NOT NULL REFERENCES invoices(id),
    razorpay_payment_id TEXT UNIQUE NOT NULL,
    razorpay_payment_link_id TEXT,
    amount NUMERIC(12,2) NOT NULL,
    method TEXT,
    bank TEXT,
    paid_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_payments_invoice ON payments(invoice_id);

-- Reminders
CREATE TABLE reminders (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    invoice_id UUID NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
    reminder_type reminder_type NOT NULL,
    sent_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    wa_message_id TEXT
);

CREATE INDEX idx_reminders_invoice ON reminders(invoice_id);

-- WhatsApp message deduplication log
CREATE TABLE wa_message_log (
    message_id TEXT PRIMARY KEY,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Razorpay event idempotency log
CREATE TABLE razorpay_events (
    event_id TEXT PRIMARY KEY,
    event_type TEXT NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    payload JSONB
);

-- Conversation state (WhatsApp confirm-before-send flow)
CREATE TABLE conversations (
    owner_phone TEXT PRIMARY KEY,
    state conversation_state NOT NULL DEFAULT 'idle',
    draft_data JSONB,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Owner-specific HSN mappings (learned from usage)
CREATE TABLE owner_hsn_mappings (
    owner_id UUID NOT NULL REFERENCES owners(id) ON DELETE CASCADE,
    item_keyword TEXT NOT NULL,
    hsn_code TEXT NOT NULL,
    gst_rate NUMERIC(4,2) NOT NULL,
    usage_count INT NOT NULL DEFAULT 1,
    PRIMARY KEY (owner_id, item_keyword)
);

-- OTP codes for authentication
CREATE TABLE otp_codes (
    phone TEXT NOT NULL,
    code TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_otp_codes_phone ON otp_codes(phone, used, expires_at);

-- updated_at trigger function
CREATE OR REPLACE FUNCTION update_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER tr_owners_updated_at BEFORE UPDATE ON owners
    FOR EACH ROW EXECUTE FUNCTION update_updated_at();
CREATE TRIGGER tr_customers_updated_at BEFORE UPDATE ON customers
    FOR EACH ROW EXECUTE FUNCTION update_updated_at();
CREATE TRIGGER tr_invoices_updated_at BEFORE UPDATE ON invoices
    FOR EACH ROW EXECUTE FUNCTION update_updated_at();
CREATE TRIGGER tr_conversations_updated_at BEFORE UPDATE ON conversations
    FOR EACH ROW EXECUTE FUNCTION update_updated_at();
