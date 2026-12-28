const std = @import("std");
const media = @import("media.zig");
const splice = @import("vision_splice.zig");
pub fn main() !void {
    const a = std.heap.page_allocator;
    const rgb = try a.alloc(u8, 640 * 360 * 3);
    defer a.free(rgb);
    for ([_]u32{ 256, 512, 1024, 2048, 4096 }) |budget| {
        var placed: [16]splice.Placed = undefined;
        var spans: [16]splice.Span = undefined;
        var prompt: [4200]u32 = undefined;
        @memset(&prompt, 0);
        var at: u32 = 1;
        for (0..16) |i| {
            @memset(rgb, @intCast(i * 15));
            const im = try media.prepareRgbImage(a, &.{}, .{ .width = 640, .height = 360, .pixels = rgb }, i, budget / 16);
            defer a.free(im.pixels);
            if (im.tokens == 0 or im.tokens > budget / 16) return error.BadCount;
            placed[i] = .{ .at = at, .tokens = im.tokens };
            @memset(prompt[at..][0..im.tokens], 200092);
            at += im.tokens + 2;
        }
        _ = try splice.plan(&spans, &placed, &prompt, 200092, budget);
        var copies: [16]splice.Copy = undefined;
        var pos: u32 = 0;
        var total: u32 = 0;
        while (pos < at) : (pos += 128) {
            for (splice.chunkCopies(&copies, &spans, pos, 128)) |copy| {
                if (copy.src_row != total) return error.CopyOrder;
                total += copy.count;
            }
        }
        if (total != at - 33) return error.CopyCount;
        std.debug.print("16 RGB images, budget {d}, used {d}, chunk copies PASS\n", .{ budget, total });
    }
}
