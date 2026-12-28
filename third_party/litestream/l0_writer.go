package litestream

// Leafen's addition to Litestream.

// ltxWriterSize is how much of an L0 file is written at once. The encoder hands
// a page over in several writes, a few bytes and then the page; put together so,
// a large file took about twice as long, in the middle of eleven pairs measured
// side by side on a busy M1 Max.
const ltxWriterSize = 256 << 10
