# Guard predictable memory costs rather than hard-coding runner-specific times.
# Input: go test -cpu=1 -bench '^BenchmarkCodecMatrix$' ./tests
BEGIN {
    split("MP3 FLAC ADTS Opus Vorbis M4A ALAC WavPack", names)
    for (i in names) {
        c = names[i]
        limit[c "/Probe"] = 4096
        limit[c "/First"] = 128 * 1024
        limit[c "/ColdSeek"] = 160 * 1024
        limit[c "/WarmSeek"] = 16 * 1024
    }
    split("AC3 EAC3 WMA1 WMA2", broadcast)
    for (i in broadcast) {
        c = broadcast[i]
        limit[c "/Probe"] = 8192
        limit[c "/First"] = limit[c "/ColdSeek"] = (c ~ /^WMA/ ? 256 : 144) * 1024
        limit[c "/WarmSeek"] = 8192
    }
    # A 4096-frame stereo S16 block needs 16 KiB of PCM plus encoded data.
    limit["WavPack/First"] = limit["WavPack/ColdSeek"] = 32 * 1024
}
/^BenchmarkCodecMatrix\// {
    key = $1
    sub(/^BenchmarkCodecMatrix\//, "", key)
    sub(/-[0-9]+$/, "", key)
    if (!(key in limit)) next
    for (i = 2; i <= NF; i++) if ($i == "B/op") {
        seen[key] = 1
        if ($(i-1) > limit[key]) {
            print key, $(i-1), "B/op exceeds budget", limit[key]
            bad = 1
        }
    }
}
END {
    for (key in limit) if (!(key in seen)) {
        print "Missing benchmark:", key
        bad = 1
    }
    exit bad + 0
}
