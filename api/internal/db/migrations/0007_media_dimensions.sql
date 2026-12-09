-- How big pictures and videos are, so the app can leave the right space for
-- them before they load (or when someone doesn't load them at all).
ALTER TABLE media ADD COLUMN width INT, ADD COLUMN height INT;
