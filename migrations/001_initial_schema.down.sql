DROP TRIGGER IF EXISTS tr_conversations_updated_at ON conversations;
DROP TRIGGER IF EXISTS tr_invoices_updated_at ON invoices;
DROP TRIGGER IF EXISTS tr_customers_updated_at ON customers;
DROP TRIGGER IF EXISTS tr_owners_updated_at ON owners;
DROP FUNCTION IF EXISTS update_updated_at();

DROP TABLE IF EXISTS otp_codes;
DROP TABLE IF EXISTS owner_hsn_mappings;
DROP TABLE IF EXISTS conversations;
DROP TABLE IF EXISTS razorpay_events;
DROP TABLE IF EXISTS wa_message_log;
DROP TABLE IF EXISTS reminders;
DROP TABLE IF EXISTS payments;
DROP TABLE IF EXISTS line_items;
DROP TABLE IF EXISTS invoices;
DROP TABLE IF EXISTS customers;
DROP TABLE IF EXISTS owners;

DROP TYPE IF EXISTS conversation_state;
DROP TYPE IF EXISTS plan_type;
DROP TYPE IF EXISTS reminder_type;
DROP TYPE IF EXISTS gst_type;
DROP TYPE IF EXISTS invoice_status;
