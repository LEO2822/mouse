# Terminal startup on macOS

Mouse 0.1.7 stayed within the startup and memory ranges of 0.1.6 on this Mac.
Its executable grew by about 0.03 MiB.

Each value is the median of 11 runs. Parentheses show the minimum and maximum.
The memory column measures resident memory (RAM in use) 250 ms after setup appears.

| Release | Setup screen (ms) | RAM (MiB) | Executable (MiB) |
| --- | ---: | ---: | ---: |
| Mouse 0.1.6 | 14.67 (6.87 to 18.66) | 15.59 (15.52 to 15.81) | 9.71 |
| Mouse 0.1.7 | 12.87 (7.37 to 17.99) | 15.61 (15.55 to 15.77) | 9.74 |
| fx 0.0.21 | 331.64 (324.30 to 335.08) | 23.75 (23.33 to 24.06) | 7.54 |

## Method

1. Use the release executables on the same Apple silicon Mac with 14 logical cores.
2. Give each launch an empty home and working directory in a 100-column, 32-row pseudo-terminal.
3. Respond to cursor, background color, device attributes and color scheme queries.
4. Time process launch through the first output containing the sign-in choices.
5. After 250 ms, sample the process with `ps -o rss=`, then stop it.
6. Exclude one warm-up per executable. Rotate the launch order each round.

All 33 measured launches reached the setup screen. The apps perform different setup work.
Terminal responses affect these timings. This test excludes sign-in, model requests, and memory use during a conversation.

## Bash reads on macOS

All 45 timed runs matched independent Go calculations. Times are medians in milliseconds across five runs per cell, after one warmup.

| Task | Serial | Same calls in parallel | Four grouped reads in parallel |
| --- | ---: | ---: | ---: |
| Scan 4,096 Go files | 1,924.85 | 713.49 | 548.75 |
| Filter 1.2 million log rows | 1,524.74 | 438.87 | 407.15 |
| Aggregate 48,000 nested JSON records | 274.51 | 76.06 | 36.90 |

The test used Mouse's command scheduler in Auto mode on a 14-core M4 Max with 36 GiB of RAM.
It rotated the order of the three variants each round. Time includes the macOS sandbox, command execution and result collection.
It excludes model calls and terminal rendering.

The file scan counted lines starting with `func ` or `func Test` and lines containing TODO in 16 groups of 256 Go files.
The other tasks used 12 groups each. One filtered slow HTTP 503 responses. The other summed timings for selected failed jobs.

The middle column changes only the scheduling hint. The last column also combines paths into four commands.
The model decides how to group paths in actual sessions. Mouse never joins arbitrary command strings.
