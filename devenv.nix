# adr-intent の開発環境
{ pkgs, lib, ... }: {
  packages = [
    pkgs.git
    pkgs.gitleaks
    pkgs.python3
    pkgs.ripgrep
    pkgs.coreutils
    pkgs.jq
    pkgs.go
    pkgs.secretspec
  ];

  # ローカル評価用ツールチェーンは公開ソースには含めない。
  imports = lib.optional (builtins.pathExists (./. + "/evaluation/make/evaluation.nix"))
    (./. + "/evaluation/make/evaluation.nix");

  # ── Git Hooks ──────────────────────────────────────────────────
  # .git が存在する場合にのみ有効化する。
  git-hooks.hooks = lib.mkIf (builtins.pathExists (./. + "/.git")) {
    plugin-commit = {
      enable = true;
      name = "ADR plugin commit checks";
      entry = "${pkgs.gnumake}/bin/make verify-commit GOFMT=${pkgs.go}/bin/gofmt GITLEAKS=${pkgs.gitleaks}/bin/gitleaks";
      stages = [ "pre-commit" ];
      pass_filenames = false;
      always_run = true;
    };
    plugin-push = {
      enable = true;
      name = "ADR plugin push checks";
      entry = "${pkgs.gnumake}/bin/make verify-push GOFMT=${pkgs.go}/bin/gofmt GITLEAKS=${pkgs.gitleaks}/bin/gitleaks";
      stages = [ "pre-push" ];
      pass_filenames = false;
      always_run = true;
    };
    no-commit-to-main = {
      enable = true;
      name = "no-commit-to-main";
      entry = "sh -c 'branch=$(git symbolic-ref --short HEAD) && [ \"$branch\" != \"main\" ] || { echo \"error: direct commit to main is prohibited. Use a feature branch.\"; exit 1; }'";
      pass_filenames = false;
      always_run = true;
    };
  };

  # ── Shell Hook ─────────────────────────────────────────────────
  enterShell = ''
    echo "adr-intent 開発環境"
    echo "  go:          $(go version 2>&1)"
  '';

  # ── Tests ──────────────────────────────────────────────────────
  enterTest = ''
    echo "Running environment tests"
    go version
  '';
}
