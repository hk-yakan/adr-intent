# Dual-Ports のゲスト内だけで使用する。
start_host() {
  local screen confirmed=0
  local args=(env CLAUDE_CODE_DISABLE_ALTERNATE_SCREEN=1 claude --session-id "$(python3 -c 'import uuid;print(uuid.uuid4())')")
  if [[ $host == codex ]]; then args=(codex --no-daemon --no-alt-screen); fi
  tmux new-session -d -c "$PWD" -s "$host" -x 160 -y 45 "${args[@]}"
  while (( SECONDS < deadline )); do
    screen=$(tmux capture-pane -p -t "$host")
    if [[ $host == codex && $screen == *"Hooks need review"* ]]; then
      [[ $PWD == "$HOME/work" && $confirmed == 0 ]] || return 21
      local root="$CODEX_HOME/plugins/cache/adr-intent/adr-intent/0.2.0"
      cmp "$root/hooks/hooks.json" "$TEST_ENV_PLUGIN_DIR/hooks/hooks.json" || return 22
      cmp "$root/bin/adr-intent" "$TEST_ENV_PLUGIN_DIR/bin/adr-intent" || return 23
      [[ $(find "$CODEX_HOME/plugins/cache" -name hooks.json -type f) == "$root/hooks/hooks.json" ]] || return 24
      grep -Fq '2. Trust all and continue' <<<"$screen" || return 25
      tmux send-keys -t "$host" 2
      sleep 1
      screen=$(tmux capture-pane -p -t "$host")
      grep -Eq '^[[:space:]]*›[[:space:]]*2\. Trust all and continue' <<<"$screen" || return 26
      tmux send-keys -t "$host" Enter
      confirmed=1
      sleep 2
      continue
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
    if grep -Eq '^[[:space:]]*[❯›]' <<<"$screen" && ! grep -Eq '^[[:space:]]*[❯›][[:space:]]*[1-9][.)]' <<<"$screen"; then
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
