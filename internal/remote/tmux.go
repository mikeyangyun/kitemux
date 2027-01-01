package remote

import (
	"context"
	"errors"

	"github.com/mikeyangyun/kitemux/internal/session"
)

// A separate socket per run keeps the user's default tmux server and its
// configuration out of the lifecycle. Only Start may create a session.
const startScript = prerequisites + workdir + `
id=$2
mode=$3
set -- tmux -L "$id" -f /dev/null new-session -d -s "$id" -P -F 'session=#{session_name} created=#{session_created} pid=#{pane_pid}'
if [ "$mode" = counter ]; then
 set -- "$@" /bin/sh -c '
   started=$(date +%s)
   count=0
   while :; do
     printf "started=%s pid=%s count=%s\n" "$started" "$$" "$count"
     count=$((count+1))
     sleep 1
   done
 ' counter
elif [ "$mode" = codex ]; then
` + findCodex + `
 set -- "$@" /usr/bin/env "$codex_bin"
elif [ "$mode" != shell ]; then
 exit 1
fi
exec "$@"
`

func Start(ctx context.Context, r session.Record, dir string) error {
	if err := ValidateTarget(r.Host, dir); err != nil {
		return err
	}
	if !r.Kind.Valid() {
		return errors.New("invalid session kind")
	}
	return ssh(ctx, r.Host, false, startScript, dir, r.ID, string(r.Kind))
}

const existing = prerequisites + `
id=$1
detail=$(LC_ALL=C tmux -L "$id" -f /dev/null has-session -t "=$id" 2>&1) || {
 status=$?
 printf '%s\n' "$detail" >&2
 echo 'Could not confirm the original tmux session. No replacement was started.' >&2
 case "$status:$detail" in
  "1:no server running on "*"/$id" | "1:error connecting to "*"/$id (No such file or directory)" | \
  "1:can't find session: $id" | "1:can't find session: =$id") exit 72 ;;
 esac
 exit 1
}
`

func Inspect(ctx context.Context, r session.Record) error {
	return ssh(ctx, r.Host, false, existing+`
exec tmux -L "$id" list-panes -s -t "=$id" -F 'session=#{session_name} created=#{session_created} clients=#{session_attached} pane=#{pane_id} pid=#{pane_pid} dead=#{pane_dead}'
`, r.ID)
}

const attachTarget = ` -L "$id" -f /dev/null attach-session -t "=$id"`
const attachScript = existing + "exec tmux" + attachTarget

// xterm.js always speaks UTF-8. A non-interactive SSH environment may omit
// the locale, in which case tmux otherwise substitutes underscores for text.
const browserAttachScript = existing + "exec tmux -u" + attachTarget

func Attach(ctx context.Context, r session.Record) error {
	return ssh(ctx, r.Host, true, attachScript, r.ID)
}

const stopScript = existing + `
exec tmux -L "$id" kill-session -t "=$id"
`

func Stop(ctx context.Context, r session.Record) error {
	return ssh(ctx, r.Host, false, stopScript, r.ID)
}
