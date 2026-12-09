-- A ThumbHash of each picture (and video poster), from which the app draws
-- a very blurry version while it loads. NULL: not made yet (it's made the
-- first time it's needed); '': it couldn't be.
ALTER TABLE media ADD COLUMN placeholder TEXT;
