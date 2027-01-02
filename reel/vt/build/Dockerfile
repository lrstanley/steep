# Zig 0.17 toolchain used to compile lib-vt to wasm32-freestanding.
# The compiler stays in this image; the host only needs Docker and Go.
# The module is built into the image. docker run writes it to stdout. The type
# manifest cmd/genabi reads is beside it, at /ghostty-vt.json.
FROM debian:bookworm-slim

RUN apt-get update \
	&& apt-get install -y --no-install-recommends ca-certificates curl xz-utils git \
	&& rm -rf /var/lib/apt/lists/*

ARG ZIG_VERSION=0.17.1
ARG ZIG_SHA256=3581863e3cbcfd0fce0efc682ce7e9e93da96668a977791d356a26d2a7e9b17a

RUN curl -fsSL -o /tmp/zig.tar.xz \
		"https://ziglang.org/download/${ZIG_VERSION}/zig-x86_64-linux-${ZIG_VERSION}.tar.xz" \
	&& echo "${ZIG_SHA256}  /tmp/zig.tar.xz" | sha256sum -c - \
	&& tar -C /opt -xJf /tmp/zig.tar.xz \
	&& ln -s "/opt/zig-x86_64-linux-${ZIG_VERSION}/zig" /usr/local/bin/zig \
	&& rm /tmp/zig.tar.xz

# Pinned libghostty-vt release. The build fetches the tag and checks that it
# still points at GHOSTTY_REV. generic keeps simd128 off so the translator does
# not require GOEXPERIMENT=simd.
ARG GHOSTTY_TAG=vt-1.1.0
ARG GHOSTTY_REV=58deb5fb92503433c9da25047f9e7932b0ef1a2c

# Ghostty turns Kitty graphics off for freestanding targets. The patch turns
# it back on, and refuses the file, temporary-file and shared-memory media,
# which need a filesystem. Direct payloads work as on any other target.
COPY kitty-freestanding.patch /kitty-freestanding.patch

# libghostty-vt keeps Glyph Protocol registrations but has no C API to read
# them. The patch keeps each entry's register command and exports the
# glossary, with a generation that changes whenever it does.
COPY glyph-glossary.patch /glyph-glossary.patch

# The C API reads a cell's hyperlink URI, but not its OSC 8 id. The patch
# exports it.
COPY hyperlink-id.patch /hyperlink-id.patch

# Ghostty treats SGR 6 as SGR 5. The patch keeps which one a style asked for,
# with SGR 6 also setting blink, so everything that reads blink stays as it was.
COPY rapid-blink.patch /rapid-blink.patch

# Ghostty always has grapheme clustering (mode 2027), which many terminals
# don't. The patch adds an option that leaves it out.
COPY grapheme-cluster.patch /grapheme-cluster.patch

# Without simd128, text, CSI sequences, and cells are read and stored one at a
# time, which is most of the time a write takes. The patch has the module import
# those loops from the host, which internal/wasmvt/loops.go has in Go. It also
# saves work around them that a program's output repeats: it interns the style of
# SGR sequences without text between them once, finds a style that was used
# before without probing for it, and moves and scrolls within a page without
# looking for the page.
COPY host-loops.patch /host-loops.patch

# ghostty_type_json describes the C API's struct layouts, in 76 KB of JSON that
# only cmd/genabi reads. It is taken from a first build with every export, and
# written to /ghostty-vt.json. The patch exports a hash of it, which the real
# module has in its place, so a test can tell that the two still match.
COPY type-json-hash.patch /type-json-hash.patch

# The C API exports about 220 functions, and package vt calls fewer than half.
# exports.list lists those. keep-exports.awk drops the rest from lib_vt.zig, so
# Zig leaves out the code only they reach.
COPY exports.list /exports.list
COPY keep-exports.awk /keep-exports.awk

RUN mkdir -p /src \
	&& cd /src \
	&& git init -q \
	&& git remote add origin https://github.com/ghostty-org/ghostty.git \
	&& git fetch --depth 1 origin tag "${GHOSTTY_TAG}" \
	&& test "$(git rev-parse "${GHOSTTY_TAG}^{commit}")" = "${GHOSTTY_REV}" \
	&& git checkout --detach --quiet "${GHOSTTY_REV}" \
	&& git apply /kitty-freestanding.patch \
	&& git apply /glyph-glossary.patch \
	&& git apply /hyperlink-id.patch \
	&& git apply /rapid-blink.patch \
	&& git apply /type-json-hash.patch \
	&& git apply /grapheme-cluster.patch \
	&& git apply /host-loops.patch \
	&& zig build -Demit-lib-vt -Dtarget=wasm32-freestanding -Dcpu=generic -Doptimize=ReleaseSmall \
	&& grep -aoz '{"schema":.*}' zig-out/bin/ghostty-vt.wasm | tr -d '\0' > /ghostty-vt.json \
	&& test -s /ghostty-vt.json \
	&& awk -f /keep-exports.awk /exports.list src/lib_vt.zig > /tmp/lib_vt.zig \
	&& mv /tmp/lib_vt.zig src/lib_vt.zig \
	&& zig build -Demit-lib-vt -Dtarget=wasm32-freestanding -Dcpu=generic -Doptimize=ReleaseSmall \
	&& mv zig-out/bin/ghostty-vt.wasm /ghostty-vt.wasm \
	&& rm -rf /src

CMD ["cat", "/ghostty-vt.wasm"]
