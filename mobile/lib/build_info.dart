enum BuildEnvironment { release, staging, development }

/// Stamped in at build time with --dart-define, matching what the services
/// get through ldflags and the web app through VITE_* variables.
class BuildInfo {
  const BuildInfo._();

  static const _unknown = 'unknown';
  static const _repositoryUrl = 'https://github.com/Gaucho-Racing/Mapache';

  static const commit = String.fromEnvironment('MAPACHE_GIT_SHA', defaultValue: _unknown);
  static const _builtAt = String.fromEnvironment('MAPACHE_BUILD_TIME', defaultValue: _unknown);
  static const _version = String.fromEnvironment('MAPACHE_VERSION');

  static String get commitShort => commit.length > 7 ? commit.substring(0, 7) : commit;
  static Uri get commitUrl => Uri.parse('$_repositoryUrl/commit/$commit');
  static DateTime? get builtAt => _builtAt == _unknown ? null : DateTime.tryParse(_builtAt);
  static String? get version => _version.isEmpty ? null : 'v${_version.replaceFirst(RegExp('^v'), '')}';

  static BuildEnvironment get environment {
    if (version != null) return BuildEnvironment.release;
    if (commit != _unknown) return BuildEnvironment.staging;
    return BuildEnvironment.development;
  }

  static String get label => switch (environment) {
    BuildEnvironment.release => 'Mapache $version',
    BuildEnvironment.staging => 'Mapache Staging - $commitShort',
    BuildEnvironment.development => 'Mapache Development',
  };
}
