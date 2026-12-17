-- One-time cleanup marker: feed-sourced jobs of curated companies that were
-- stored under the employer-name key before collect.alignEmployerKeys existed
-- duplicate the company's own ATS job. The matching rules need Go text
-- normalisation, so this migration only arms the step; collect.MergeFeedDuplicates
-- runs at startup while the value is 'pending' and then sets it to 'done'.
INSERT OR IGNORE INTO settings(key, value) VALUES ('cleanup.feed_duplicates.0901', 'pending');
