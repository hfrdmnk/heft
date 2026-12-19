#!/usr/bin/env sh
set -eu

# The repository DID survives renames and transfers on Tangled, unlike dominikhofer.me/heft.
TANGLED_URL="git@tangled.org:did:plc:qija6lns6lksap4trirkl6br"

# Namespaces of their own keep origin/HEAD and local-only branches and tags out of the mirror.
git fetch --prune origin '+refs/heads/*:refs/mirror/heads/*' '+refs/tags/*:refs/mirror/tags/*'

if [ -z "${GIT_SSH_COMMAND:-}" ] && [ -f "$HOME/.ssh/tangled" ]; then
    export GIT_SSH_COMMAND="ssh -i $HOME/.ssh/tangled -o IdentitiesOnly=yes"
fi

git push --force --prune "$TANGLED_URL" 'refs/mirror/heads/*:refs/heads/*' 'refs/mirror/tags/*:refs/tags/*'
