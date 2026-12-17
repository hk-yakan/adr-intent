# Trinity のゲスト内だけで使用する。
export PATH="$HOME/.local/bin:$PATH"
start_host() {
  local screen confirmed=0
  local args=(env CLAUDE_CODE_DISABLE_ALTERNATE_SCREEN=1 claude --session-id "$(python3 -c 'import uuid;print(uuid.uuid4())')")
  if [[ $host == codex ]]; then args=(codex --no-daemon --no-alt-screen); fi
  if [[ $host == agy ]]; then args=(agy); fi
  tmux new-session -d -c "$PWD" -s "$host" -x 160 -y 45 "${args[@]}"
  while (( SECONDS < deadline )); do
    screen=$(tmux capture-pane -p -t "$host")
    if [[ $host == codex && $screen == *"Hooks need review"* ]]; then
      return 21
    fi
    if grep -Eiq 'trust (this|the|these)|do you trust|folder you trust' <<<"$screen"; then
      [[ $PWD == "$HOME/work" && $confirmed == 0 ]] || return 27
      grep -Fq "$PWD" <<<"$screen" || grep -Fq '~/work' <<<"$screen" || return 28
      grep -Eiq '^[[:space:]]*[›❯>][[:space:]]*(1[.)][[:space:]]*)?Yes, (I trust|continue)' <<<"$screen" || return 23
      tmux send-keys -t "$host" Enter
      confirmed=1
      sleep 2
      continue
    fi
    if grep -Eq '^[[:space:]]*[❯›>]' <<<"$screen" && ! grep -Eq '^[[:space:]]*[❯›>][[:space:]]*[1-9][.)]' <<<"$screen"; then
      sleep 2
      screen=$(tmux capture-pane -p -t "$host")
      if ! grep -Eiq 'trust (this|the|these)|do you trust|folder you trust' <<<"$screen"; then return 0; fi
    fi
    sleep 1
  done
  return 13
}
wait_screen() {
  local screen
  while (( SECONDS < deadline )); do
    screen=$(tmux capture-pane -p -t "$host")
    if grep -Fq "$1" <<<"$screen"; then return 0; fi
    sleep 1
  done
  return 15
}
