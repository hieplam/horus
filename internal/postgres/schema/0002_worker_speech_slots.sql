-- The schema horus, version 2: the worker row holds the count of speech
-- slots (HORUS_SPEECH_CONCURRENCY) next to the count of image slots. A row
-- that a worker of version 1 wrote has NULL: the program reads it as 0.
ALTER TABLE horus.workers ADD COLUMN speech_slots integer;
