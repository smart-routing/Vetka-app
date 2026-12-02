import 'service_ip_ranges.dart';
import 'routing_rule.dart';
import 'dart:convert';
import 'dart:io';

/// Каталог сервисов и план маршрутизации.
///
/// Сервис — именованная группа доменов: либо запись загруженного каталога
/// (`ServiceCatalogSource`), либо собственный список пользователя. Выбор
/// сервисов превращается в [RoutingPlan], а его компилирует в правила
/// sing-box `SingBoxConfig`.
enum RouteTarget { direct, proxy, block }

enum RoutingMode {
  allTraffic('Весь трафик через VPN', 'Весь трафик'),
  selectedProxy('Выбранные сервисы через VPN', 'Выбранные через VPN'),
  selectedDirect('Выбранные сервисы без VPN', 'Выбранные без VPN');

  const RoutingMode(this.label, this.shortLabel);
  final String label;
  final String shortLabel;
}

/// Один сервис каталога: идентификатор, название, раздел и домены.
///
/// [domains] — суффиксы без ведущей точки: `youtube.com` покрывает и
/// `youtube.com`, и `yt.youtube.com`. Значения обязаны пройти
/// [canonicalDomainSuffix] до попадания сюда. Для точных имён используется [canonicalDomain].
class ServiceEntry {
  const ServiceEntry(
    this.id,
    this.name,
    this.category,
    this.domains, {
    this.exactDomains = const [],
    this.exclusions = const [],
    this.platforms = const ['ios'],
    this.icon,
    this.source,
    this.verifiedAt,
    this.omittedRules = 0,
  });

  List<String> get ipCidrs => serviceIpRanges[id] ?? const [];

  final String id;
  final String name;
  final String category;
  final List<String> domains;
  final List<String> exactDomains;
  final List<String> exclusions;
  final List<String> platforms;
  final String? icon;
  final String? source;
  final String? verifiedAt;
  final int omittedRules;

  Map<String, Object> toJson() => {
    'id': id,
    'name': name,
    'category': category,
    'domains': domains,
    'exactDomains': exactDomains,
    'exclusions': exclusions,
    'platforms': platforms,
    'icon': ?icon,
    'source': ?source,
    'verifiedAt': ?verifiedAt,
    'omittedRules': omittedRules,
  };

  /// Разбирает запись кэша каталога.
  ///
  /// Бросает [FormatException] на повреждённом элементе: кэш целиком
  /// отбрасывается и загружается заново, поэтому частично прочитанный
  /// сервис показал бы пользователю неполный список без объяснения.
  factory ServiceEntry.fromJson(Map<String, dynamic> json) {
    final domains = (json['domains'] as List<dynamic>)
        .map((value) => value as String)
        .toList();
    return ServiceEntry(
      json['id'] as String,
      json['name'] as String,
      json['category'] as String,
      domains.map(canonicalDomain).toList(),
      exactDomains: (json['exactDomains'] as List? ?? [])
          .cast<String>()
          .map(canonicalDomain)
          .toList(),
      exclusions: (json['exclusions'] as List? ?? [])
          .cast<String>()
          .map(canonicalDomain)
          .toList(),
      platforms: (json['platforms'] as List? ?? ['ios']).cast<String>(),
      icon: json['icon'] as String?,
      source: json['source'] as String?,
      verifiedAt: json['verifiedAt'] as String?,
      omittedRules: json['omittedRules'] as int? ?? 0,
    );
  }

  @override
  String toString() => 'ServiceEntry($id, ${domains.length} доменов)';
}

/// Domain routing rules for iOS.
/// Legacy callers without an explicit mode retain empty-selection full tunnel.
/// Explicit selective mode with no rules sends traffic directly.
class RoutingPlan {
  RoutingPlan(
    Iterable<ServiceEntry> entries, {
    RoutingMode? mode,
    Iterable<UserRoutingRule> userRules = const [],
  }) : userRules = UserRoutingRule.validate(userRules),
       services = List.unmodifiable(entries),
       domains = List.unmodifiable(
         entries.expand((s) => s.domains).toSet().toList()..sort(),
       ),
       exactDomains = List.unmodifiable(
         entries.expand((s) => s.exactDomains).toSet().toList()..sort(),
       ),
       ipCidrs = List.unmodifiable(
         entries.expand((s) => s.ipCidrs).toSet().toList()..sort(),
       ),
       exclusions = List.unmodifiable(
         entries.expand((s) => s.exclusions).toSet().toList()..sort(),
       ),
       mode =
           mode ??
           (entries.every(
                 (s) =>
                     s.domains.isEmpty &&
                     s.exactDomains.isEmpty &&
                     s.ipCidrs.isEmpty,
               )
               ? RoutingMode.allTraffic
               : RoutingMode.selectedProxy);

  final List<UserRoutingRule> userRules;
  final List<ServiceEntry> services;
  final List<String> domains;
  final List<String> exactDomains;
  final List<String> exclusions;
  final List<String> ipCidrs;
  final RoutingMode mode;
  late final Set<String> _exactSet = exactDomains.toSet();
  late final Set<String> _suffixSet = domains.toSet();
  late final Set<String> _exclusionSet = exclusions.toSet();
  bool get isFullTunnel => mode == RoutingMode.allTraffic;
  bool get hasDomainRules => domains.isNotEmpty || exactDomains.isNotEmpty;
  bool get hasRules => hasDomainRules || ipCidrs.isNotEmpty;
  RouteTarget get defaultTarget => mode == RoutingMode.selectedProxy
      ? RouteTarget.direct
      : RouteTarget.proxy;
  RouteTarget get selectedTarget => mode == RoutingMode.selectedDirect
      ? RouteTarget.direct
      : RouteTarget.proxy;

  late final String signature = _signature();
  String _signature() {
    final active = userRules
        .where((rule) => rule.enabled)
        .map((rule) => rule.route)
        .toList();
    return '$mode|${domains.join(',')}|${exactDomains.join(',')}|${exclusions.join(',')}|${ipCidrs.join(',')}'
        '${active.isEmpty ? '' : '|rules:${jsonEncode(active)}'}';
  }

  RouteTarget resolveResource(String input) {
    if (InternetAddress.tryParse(input) == null) return resolve(input);
    for (final rule in userRules) {
      if (rule.matches(input)) {
        return RouteTarget.values.byName(rule.action.name);
      }
    }
    if (!isFullTunnel &&
        ipCidrs.any((cidr) => UserRoutingRule.matchesCidr(input, cidr))) {
      return selectedTarget;
    }
    return defaultTarget;
  }

  static bool _matchesSuffixSet(String host, Set<String> suffixes) {
    if (suffixes.isEmpty) return false;
    var offset = 0;
    while (true) {
      final candidate = offset == 0 ? host : host.substring(offset);
      if (suffixes.contains(candidate)) return true;
      final dot = host.indexOf('.', offset);
      if (dot < 0 || dot + 1 >= host.length) return false;
      offset = dot + 1;
    }
  }

  // Preserve the existing strict domain-only API for all platform callers.
  RouteTarget resolve(String input) {
    final label = input.trim().toLowerCase();
    final host = !label.contains('.') && _suffixSet.contains(label)
        ? label
        : canonicalDomain(input);
    return _resolveHost(host);
  }

  /// Evaluate the service's rules even when the service is absent from this plan.
  Iterable<RouteTarget> domainTargetsFor(ServiceEntry service) sync* {
    for (final suffix in service.domains) {
      yield _resolveHost(canonicalDomainSuffix(suffix));
    }
    for (final domain in service.exactDomains) {
      yield _resolveHost(canonicalDomain(domain));
    }
  }

  RouteTarget _resolveHost(String host) {
    for (final rule in userRules) {
      if (rule.matches(host)) {
        return RouteTarget.values.byName(rule.action.name);
      }
    }
    if (isFullTunnel) return RouteTarget.proxy;
    if (_matchesSuffixSet(host, _exclusionSet)) {
      return defaultTarget;
    }
    return _exactSet.contains(host) || _matchesSuffixSet(host, _suffixSet)
        ? selectedTarget
        : defaultTarget;
  }

  Map<String, Object> toJson() => {
    'schema': 'smart-routing/plan-v3',
    'mode': mode.name,
    'default': defaultTarget.name,
    'services': services
        .map(
          (s) => {
            'id': s.id,
            'domain_suffix': s.domains,
            'domain': s.exactDomains,
            'exclusions': s.exclusions,
            if (s.ipCidrs.isNotEmpty) 'ip_cidr': s.ipCidrs,
            'target': selectedTarget.name,
          },
        )
        .toList(),
  };
}

final _topLevelSuffix = RegExp(r'^[a-z]{2,63}$');

/// Repository suffix rules can cover a whole DNS zone, such as `youtube`.
String canonicalDomainSuffix(String input) {
  final value = input.trim().toLowerCase();
  if (_topLevelSuffix.hasMatch(value)) return value;
  return canonicalDomain(value);
}

String canonicalDomain(String input) {
  var host = input.trim().toLowerCase();
  if (host.endsWith('.')) host = host.substring(0, host.length - 1);
  if (host.length > 253) {
    throw const FormatException('Домен длиннее 253 символов.');
  }
  final labels = host.split('.');
  if (labels.length < 2 ||
      !RegExp('[a-z]').hasMatch(host) ||
      labels.any(
        (label) =>
            label.isEmpty ||
            label.length > 63 ||
            !RegExp(r'^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$').hasMatch(label),
      )) {
    throw const FormatException('Введите домен без https://, пути и порта.');
  }
  return host;
}
