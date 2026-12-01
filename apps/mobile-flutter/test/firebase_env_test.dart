import 'package:flutter_test/flutter_test.dart';
import 'package:tep_mobile/app_scope.dart';
import 'package:tep_mobile/core/analytics.dart';
import 'package:tep_mobile/core/firebase_env.dart';
import 'package:tep_mobile/data/mock_api_client.dart';

class _RecordingAnalytics implements Analytics {
  final calls = <String>[];
  @override
  Future<void> logEvent(String name, [Map<String, Object> params = const {}]) async => calls.add('event:$name');
  @override
  Future<void> logScreen(String screen) async => calls.add('screen:$screen');
  @override
  Future<void> setUserId(String? id) async => calls.add('user:$id');
}

const _webOnly = FirebaseEnv(
  projectId: 'demo-project',
  messagingSenderId: '123',
  web: FirebaseAppValues(apiKey: 'web-key', appId: '1:123:web:abc'),
  analyticsEnabled: true,
);

void main() {
  test('a web registration is never reused on Android or iOS', () {
    expect(_webOnly.isConfiguredFor(FirebasePlatform.web), isTrue);
    expect(_webOnly.isConfiguredFor(FirebasePlatform.android), isFalse);
    expect(_webOnly.isConfiguredFor(FirebasePlatform.ios), isFalse);
    expect(_webOnly.isConfiguredFor(FirebasePlatform.other), isFalse);
  });

  test('incomplete config is treated as not configured', () {
    const noProject = FirebaseEnv(projectId: '', messagingSenderId: '123', web: FirebaseAppValues(apiKey: 'k', appId: 'a'));
    const noAppId = FirebaseEnv(projectId: 'p', messagingSenderId: '123', web: FirebaseAppValues(apiKey: 'k', appId: ''));
    expect(noProject.isConfiguredFor(FirebasePlatform.web), isFalse);
    expect(noAppId.isConfiguredFor(FirebasePlatform.web), isFalse);
  });

  test('build without dart-defines has no Firebase and analytics off', () {
    final env = FirebaseEnv.fromEnvironment();
    expect(env.analyticsEnabled, isFalse);
    expect(env.isConfiguredFor(FirebasePlatform.web), isFalse);
  });

  test('initAnalytics stays offline when disabled or unconfigured', () async {
    const disabled = FirebaseEnv(projectId: 'p', messagingSenderId: '1', web: FirebaseAppValues(apiKey: 'k', appId: 'a'));
    expect(await initAnalytics(disabled, platform: FirebasePlatform.web), isA<NoopAnalytics>());
    expect(await initAnalytics(_webOnly, platform: FirebasePlatform.android), isA<NoopAnalytics>());
  });

  test('session reports only the numeric user id, and clears it on logout', () async {
    final a = _RecordingAnalytics();
    final s = SessionController(MockApiClient(latency: Duration.zero), analytics: a);
    await s.login('demo@tep.dev', 'Passw0rd!');
    final id = s.user!.id;
    expect(a.calls, ['user:$id', 'event:login']);
    expect(a.calls.join(), isNot(contains('@')));
    await s.logout();
    expect(a.calls.last, 'user:null');
  });
}
