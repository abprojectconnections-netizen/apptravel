import 'dart:async';
import 'dart:convert';

import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:tep_mobile/data/http_api_client.dart';
import 'package:tep_mobile/data/token_store.dart';
import 'package:tep_mobile/main.dart';

const _me = {'id': 1, 'email': 'demo@tep.dev', 'firstName': 'Demo', 'lastName': 'User', 'role': 'traveler', 'roles': ['traveler']};

/// Tiny fake of the auth part of services/api-go: refresh tokens rotate, an old one is refused.
class FakeAuthServer {
  int _n = 0;
  final valid = <String>{};
  int refreshCalls = 0;
  final paths = <String>[];
  Completer<void>? holdRefresh;

  Map<String, Object?> _issue() {
    _n++;
    final rt = 'rt$_n';
    valid.add(rt);
    return {'accessToken': 'at$_n', 'refreshToken': rt, 'expiresIn': 900};
  }

  late final client = MockClient((req) async {
    paths.add('${req.method} ${req.url.path}');
    final body = req.body.isEmpty ? const <String, Object?>{} : (jsonDecode(req.body) as Map).cast<String, Object?>();
    http.Response json(int code, Object o) => http.Response(jsonEncode(o), code, headers: {'content-type': 'application/json'});
    switch (req.url.path) {
      case '/v1/auth/login':
        return json(200, _issue());
      case '/v1/auth/refresh':
        refreshCalls++;
        if (holdRefresh != null) await holdRefresh!.future;
        if (!valid.remove(body['refreshToken'])) return json(401, {'code': 'UNAUTHORIZED', 'title': 'Unauthorized'});
        return json(200, _issue());
      case '/v1/auth/logout':
        valid.remove(body['refreshToken']);
        return http.Response('', 204);
      case '/v1/me':
        final auth = req.headers['Authorization'] ?? '';
        if (auth == 'Bearer expired') return json(401, {'code': 'UNAUTHORIZED', 'title': 'Unauthorized'});
        return json(200, _me);
    }
    return json(404, {'code': 'NOT_FOUND', 'title': 'Not Found'});
  });

  HttpApiClient api(TokenStore store) => HttpApiClient(baseUrl: 'http://api.test', client: client, tokenStore: store);
}

void main() {
  test('login saves only the refresh token; logout clears it', () async {
    final srv = FakeAuthServer();
    final store = MemoryTokenStore();
    final api = srv.api(store);
    await api.login('demo@tep.dev', 'Passw0rd!');
    expect(await store.readRefreshToken(), 'rt1');
    await api.logout();
    expect(await store.readRefreshToken(), isNull);
    expect(srv.valid, isEmpty, reason: 'server-side token revoked too');
  });

  test('a new app run restores the session and saves the rotated token', () async {
    final srv = FakeAuthServer();
    final store = MemoryTokenStore();
    await srv.api(store).login('demo@tep.dev', 'Passw0rd!');

    final nextRun = srv.api(store); // fresh client, same store = app restarted
    expect(await nextRun.restoreSession(), isTrue);
    expect(await store.readRefreshToken(), 'rt2', reason: 'rotated token persisted');
    expect((await nextRun.me()).email, 'demo@tep.dev');
  });

  test('a refused refresh token is forgotten; nothing saved means no restore', () async {
    final srv = FakeAuthServer();
    final store = MemoryTokenStore();
    expect(await srv.api(store).restoreSession(), isFalse);
    expect(srv.refreshCalls, 0, reason: 'no saved token, no request');

    await store.writeRefreshToken('revoked');
    expect(await srv.api(store).restoreSession(), isFalse);
    expect(await store.readRefreshToken(), isNull);
  });

  test('a network error keeps the saved token for the next launch', () async {
    final store = MemoryTokenStore();
    await store.writeRefreshToken('rt-keep');
    final offline = HttpApiClient(
      baseUrl: 'http://api.test',
      client: MockClient((_) async => throw http.ClientException('offline')),
      tokenStore: store,
    );
    expect(await offline.restoreSession(), isFalse);
    expect(await store.readRefreshToken(), 'rt-keep');
  });

  test('parallel restores share one refresh (no token reuse → no family revocation)', () async {
    final srv = FakeAuthServer();
    final store = MemoryTokenStore();
    await srv.api(store).login('demo@tep.dev', 'Passw0rd!');
    final api = srv.api(store);
    srv.holdRefresh = Completer<void>();
    final a = api.restoreSession();
    final b = api.restoreSession();
    srv.holdRefresh!.complete();
    expect(await Future.wait([a, b]), [true, true]);
    expect(srv.refreshCalls, 1);
  });

  testWidgets('app start with a saved session skips the login form', (tester) async {
    final srv = FakeAuthServer();
    final store = MemoryTokenStore();
    await tester.runAsync(() => srv.api(store).login('demo@tep.dev', 'Passw0rd!'));

    await tester.pumpWidget(TepApp(api: srv.api(store), modeLabel: 'http'));
    // Real (mock-client) futures: let them complete outside the fake clock, then settle.
    for (var i = 0; i < 5 && find.byKey(const Key('submit')).evaluate().isEmpty && find.byKey(const Key('session-restoring')).evaluate().isNotEmpty; i++) {
      await tester.runAsync(() => Future<void>.delayed(const Duration(milliseconds: 20)));
      await tester.pump();
    }
    expect(find.byKey(const Key('submit')), findsNothing, reason: 'restored, so no login form');
    expect(find.byKey(const Key('session-restoring')), findsNothing);
    expect(srv.paths, containsAllInOrder(['POST /v1/auth/refresh', 'GET /v1/me']));
  });
}
