#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
# Is a Git tag, an OCI tag or a GitHub release absent? A guard before a
# release or a push that must not replace one. An error while asking is
# not taken for "absent": `git ls-remote --exit-code` exits 2 for no match
# and 128 when it cannot reach the remote, and an `if` on it took both for
# "no tag" (E5-7, docs/developer/a5-elmos-20261229.md).
#
# Usage: scripts/ci/absent.sh tag REMOTE REF      (refs/tags/NAME)
#        scripts/ci/absent.sh oci REFERENCE       (oras, logged in first)
#        scripts/ci/absent.sh release REPO TAG    (gh api, GH_TOKEN set;
#                                                 drafts count)
# Exit status: 0 absent, 1 present, 2 could not tell. Prints a FAIL line
# on 1 and 2.
set -uo pipefail

case "${1:-}" in
tag)
	remote=${2:?REMOTE} ref=${3:?REF}
	git ls-remote --exit-code "$remote" "$ref" >/dev/null
	rc=$?
	case $rc in
	0) echo "FAIL: $ref exists at $remote" >&2; exit 1 ;;
	2) exit 0 ;;
	*) echo "FAIL: git ls-remote $remote $ref failed ($rc): not known to be absent" >&2; exit 2 ;;
	esac
	;;
oci)
	ref=${2:?REFERENCE}
	out=$(oras manifest fetch "$ref" 2>&1 >/dev/null)
	rc=$?
	if [ "$rc" -eq 0 ]; then
		echo "FAIL: $ref exists" >&2
		exit 1
	fi
	# oras prints the registry's error: "not found" (404, MANIFEST_UNKNOWN)
	# is absence; anything else (401, 403, 5xx, a network error) is not
	if grep -qiE 'not found|manifest unknown|404' <<<"$out"; then
		exit 0
	fi
	echo "FAIL: oras manifest fetch $ref failed ($rc), not with not found: $out" >&2
	exit 2
	;;
release)
	repo=${2:?REPO} tag=${3:?TAG}
	# the list first, so a failing gh api is an error and not "no such
	# release" (R4-6)
	if ! tags=$(gh api --paginate "repos/$repo/releases" -q '.[].tag_name'); then
		echo "FAIL: cannot list the releases of $repo: not known to be absent" >&2
		exit 2
	fi
	if grep -qxF -- "$tag" <<<"$tags"; then
		echo "FAIL: a release or draft for $tag exists" >&2
		exit 1
	fi
	exit 0
	;;
*)
	echo "usage: absent.sh tag REMOTE REF | oci REFERENCE | release REPO TAG" >&2
	exit 2
	;;
esac
