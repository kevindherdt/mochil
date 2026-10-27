self: { config, lib, pkgs, ... }:
let cfg = config.services.opdshelf;
in {
  options.services.opdshelf = {
    enable = lib.mkEnableOption "OPDShelf filesystem-first OPDS server";
    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.system}.default;
      description = "OPDShelf package to run.";
    };
    library = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "/srv/books";
      description = "Legacy single-library path. Use configFile for multiple libraries.";
    };
    configFile = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "/etc/opdshelf/config.json";
      description = "JSON configuration file for multiple filesystem or Calibre libraries.";
    };
    listen = lib.mkOption { type = lib.types.str; default = "0.0.0.0:8080"; };
    publicURL = lib.mkOption { type = lib.types.str; default = ""; example = "https://books.example.com"; };
    scanEvery = lib.mkOption { type = lib.types.str; default = "10m"; };
    environmentFile = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "/run/secrets/opdshelf";
      description = "Optional file containing OPDSHELF_USERNAME and OPDSHELF_PASSWORD.";
    };
  };

  config = lib.mkIf cfg.enable {
    assertions = [{
      assertion = (cfg.configFile != null) != (cfg.library != null);
      message = "services.opdshelf requires exactly one of configFile or library";
    }];
    users.users.opdshelf = { isSystemUser = true; group = "opdshelf"; description = "OPDShelf service user"; };
    users.groups.opdshelf = {};
    systemd.services.opdshelf = {
      description = "OPDShelf ebook catalogue";
      wantedBy = [ "multi-user.target" ];
      after = [ "network.target" ];
      serviceConfig = {
        User = "opdshelf";
        Group = "opdshelf";
        StateDirectory = "opdshelf";
        WorkingDirectory = "/var/lib/opdshelf";
        ExecStart = if cfg.configFile != null then
          "${cfg.package}/bin/opdshelf -config ${lib.escapeShellArg (toString cfg.configFile)}"
        else lib.concatStringsSep " " [
          "${cfg.package}/bin/opdshelf"
          "-library" (lib.escapeShellArg cfg.library)
          "-cache /var/lib/opdshelf/catalog.json"
          "-listen" (lib.escapeShellArg cfg.listen)
          "-scan-every" (lib.escapeShellArg cfg.scanEvery)
          "-public-url" (lib.escapeShellArg cfg.publicURL)
        ];
        EnvironmentFile = lib.optional (cfg.environmentFile != null) cfg.environmentFile;
        Restart = "on-failure";
        RestartSec = 2;
        NoNewPrivileges = true;
        PrivateTmp = true;
        ProtectSystem = "strict";
        ProtectHome = true;
        ReadOnlyPaths = lib.optional (cfg.library != null) cfg.library;
      };
    };
  };
}
