# ai/share/zsh/umbra.zsh — source it from ~/.zshrc, from a clone of umbra:
#   source <umbra clone>/ai/share/zsh/umbra.zsh
#
# A "[work] " tag for the prompt. It reads the Mode Umbra records (ADR 0055) without starting a
# process; `umbra mode --prompt` prints the same for other shells.
#   setopt prompt_subst
#   PROMPT='$(um_prompt_tag)'$PROMPT
um_prompt_tag() {
  local m= f=${XDG_STATE_HOME:-$HOME/.local/state}/umbra/mode
  [[ -r $f ]] && m=$(<"$f")
  [[ $m == work ]] && print -n -- '[work] '
  return 0
}
