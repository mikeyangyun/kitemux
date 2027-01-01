package remote

import (
	"context"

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
fi
exec "$@"
`

func Start(ctx context.Context, r session.Record, dir string, counter bool) error {
	if err := ValidateTarget(r.Host, dir); err != nil {
		return err
	}
	mode := "shell"
	if counter {
		mode = "counter"
	}
	return ssh(ctx, r.Host, false, startScript, dir, r.ID, mode)
}

const existing = prerequisites + `
id=$1
if ! tmux -L "$id" -f /dev/null has-session -t "=$id"; then
 echo 'Could not confirm the original tmux session. No replacement was started.' >&2
 exit 1
fi
`

func Inspect(ctx context.Context, r session.Record) error {
	return ssh(ctx, r.Host, false, existing+`
exec tmux -L "$id" list-panes -s -t "=$id" -F 'session=#{session_name} created=#{session_created} clients=#{session_attached} pane=#{pane_id} pid=#{pane_pid} dead=#{pane_dead}'
`, r.ID)
}

const attachScript = existing + `
exec tmux -L "$id" -f /dev/null attach-session -t "=$id"
`

func Attach(ctx context.Context, r session.Record) error {
	return ssh(ctx, r.Host, true, attachScript, r.ID)
}

func Stop(ctx context.Context, r session.Record) error {
	return ssh(ctx, r.Host, false, existing+`
exec tmux -L "$id" kill-session -t "=$id"
`, r.ID)
}
