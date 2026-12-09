-- A voice message's waveform: how loud each part is, 48 levels from 0 to 1,
-- made by the API with ffmpeg (media.Waveform) when it's uploaded, or the
-- first time an older one's shown. NULL: not made yet; empty: couldn't be.
ALTER TABLE media ADD COLUMN waveform real[];
