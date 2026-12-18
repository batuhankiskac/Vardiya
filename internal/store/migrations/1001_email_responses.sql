-- Application-response e-mails detected from the mailbox. message_id is the
-- dedup key (Message-ID header, or a deterministic derived id when missing).
-- job_id is 0 when the response could not be matched unambiguously; such rows
-- are still kept so the message is never re-processed on later scans.

CREATE TABLE email_responses (
    message_id    TEXT PRIMARY KEY,
    job_id        INTEGER NOT NULL DEFAULT 0,
    kind          TEXT NOT NULL,              -- interview | offer | rejected | received
    subject       TEXT NOT NULL DEFAULT '',
    from_addr     TEXT NOT NULL DEFAULT '',
    received_at   TEXT NOT NULL DEFAULT '',
    applied_state TEXT NOT NULL DEFAULT '',   -- tracker state before the e-mail
    new_state     TEXT NOT NULL DEFAULT '',   -- state after applying the e-mail
    excerpt       TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL
);

CREATE INDEX email_responses_received ON email_responses(received_at DESC);
CREATE INDEX email_responses_job ON email_responses(job_id);
CREATE INDEX email_responses_created ON email_responses(created_at DESC);
