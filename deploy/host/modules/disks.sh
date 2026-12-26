# shellcheck shell=bash
# Disk health: lets the panel show what each disk says about its own state
# (SMART), and tell you when one starts to fail (docs/NOTICES.md).
#
# No settings. The helper asks the disks every six hours at most, and never
# wakes one that has spun down.

module_disks() {
	local had=no
	if command -v smartctl >/dev/null; then had=yes; fi
	need_packages smartmontools
	# The package starts a daemon of its own that asks the disks every half
	# hour and mails root. CirrusUX does its own asking. One that was here
	# before is yours, and stays.
	if [ "$had" = no ] && [ "$MODE" = apply ] && unit_enabled smartmontools.service; then
		change "switch off smartmontools' own checker (CirrusUX asks the disks itself)" "systemctl enable --now smartmontools.service" \
			systemctl disable --now smartmontools.service
	fi
}
