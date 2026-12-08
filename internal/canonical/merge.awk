# merge.awk prints an .htaccess file without the managed pldi canonical-domain
# block and without a legacy "# WWW Redirect" block, trimming leading blank
# lines. The caller writes the new managed block above this output.
#
# A legacy block is removed only when every line up to its first </IfModule>
# looks like part of the redirect; otherwise it is kept as-is.
# Exits 2 when a pldi block has no END marker, so the file is never truncated.

function emit(line) {
  if (!started && line ~ /^[[:space:]]*\r?$/) return
  started = 1
  print line
}

function flush_legacy(   i) {
  for (i = 1; i <= nbuf; i++) emit(buf[i])
  nbuf = 0
  legacy = 0
}

{
  line = $0
  if (pldi) {
    if (line ~ /^[[:space:]]*# END pldi canonical-domain[[:space:]]*\r?$/) pldi = 0
    next
  }
  if (legacy) {
    buf[++nbuf] = line
    if (line ~ /^[[:space:]]*<\/IfModule>[[:space:]]*\r?$/) {
      nbuf = 0
      legacy = 0
      next
    }
    if (line ~ /^[[:space:]]*\r?$/ ||
        line ~ /^[[:space:]]*#/ ||
        line ~ /^[[:space:]]*<IfModule[[:space:]]+mod_rewrite\.c>[[:space:]]*\r?$/ ||
        line ~ /^[[:space:]]*Rewrite(Engine|Cond|Rule)[[:space:]]/) next
    flush_legacy()
    next
  }
  if (line ~ /^[[:space:]]*# BEGIN pldi canonical-domain[[:space:]]*\r?$/) {
    pldi = 1
    next
  }
  if (line ~ /^[[:space:]]*#[[:space:]]*WWW Redirect/) {
    legacy = 1
    nbuf = 0
    buf[++nbuf] = line
    next
  }
  emit(line)
}

END {
  if (pldi) {
    print "pldi: unterminated pldi canonical-domain block in .htaccess" > "/dev/stderr"
    exit 2
  }
  if (legacy) flush_legacy()
}
