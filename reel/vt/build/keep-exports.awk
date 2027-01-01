# Removes each ghostty_* export that exports.list does not list from lib_vt.zig.
# Fails when a listed export is not there, such as after an upstream rename.
#
#	awk -f keep-exports.awk exports.list src/lib_vt.zig
FNR == NR {
	if ($1 != "") keep[$1] = 1
	next
}
/@export\(&.*\.name = "ghostty_[a-z0-9_]+"/ {
	match($0, /"ghostty_[a-z0-9_]+"/)
	name = substr($0, RSTART + 1, RLENGTH - 2)
	if (!(name in keep)) next
	found[name] = 1
}
{ print }
END {
	for (name in keep) {
		if (name in found) continue
		print "keep-exports: no export named " name > "/dev/stderr"
		missing = 1
	}
	exit missing
}
