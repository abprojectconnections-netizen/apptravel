import 'api_client.dart';
import 'mock_fixtures.dart';
import 'mock_portal.dart';
import 'models.dart';
import 'models_engage.dart';

/// Mock implementation of the engagement endpoints. Mixed into `MockApiClient`
/// (API_MODE=mock); behaviour mirrors services/api-go `handlers_engage.go`.
mixin MockEngage implements ApiClient {
  Duration get mockLatency;
  bool get mockSignedIn;
  DateTime mockNow();
  MockPortal get mockPortal;
  UserProfile get mockUser;

  UserSettings _settings = const UserSettings();
  final List<Coupon> _coupons = [
    const Coupon(id: 1, code: 'WELCOME10', title: 'ส่วนลดสมาชิกใหม่ 10%', detail: 'ลดสูงสุด ฿500 เมื่อใช้จ่ายขั้นต่ำ ฿1,000', minSpend: 1000, maxDiscount: 500, expiry: '2026-12-31', status: 'available'),
    const Coupon(id: 2, code: 'SEA200', title: 'ลด ฿200 ทริปทะเล', detail: 'เมื่อใช้จ่ายขั้นต่ำ ฿2,000', minSpend: 2000, maxDiscount: 200, expiry: '2026-11-30', status: 'available'),
    const Coupon(id: 3, code: 'OLD50', title: 'คูปองหมดอายุ', detail: 'ลด ฿50', minSpend: 500, maxDiscount: 50, expiry: '2025-12-31', status: 'expired'),
  ];
  late final List<AppNotification> _notifs = [
    AppNotification(id: 1, type: 'promo', title: 'คูปองต้อนรับ', message: 'รับส่วนลด 10% สำหรับการจองแรก', read: false, createdAt: mockNow().subtract(const Duration(hours: 2))),
    AppNotification(id: 2, type: 'trip', title: 'ทริปใกล้ถึงแล้ว', message: 'เตรียมตัวสำหรับทริปภูเก็ตของคุณ', read: false, createdAt: mockNow().subtract(const Duration(hours: 20))),
    AppNotification(id: 3, type: 'booking', title: 'การจองสำเร็จ', message: 'การจองของคุณได้รับการยืนยันแล้ว', read: true, createdAt: mockNow().subtract(const Duration(days: 2))),
    AppNotification(id: 4, type: 'system', title: 'ยินดีต้อนรับสู่ TEP', message: 'เริ่มวางแผนทริปแรกของคุณได้เลย', read: true, createdAt: mockNow().subtract(const Duration(days: 5))),
  ];
  final List<SavedTrip> _trips = [];
  final List<Review> _reviews = [];
  late final List<Post> _posts = [
    Post(id: 1, authorId: 'm_nok', type: 'story', destination: 'ภูเก็ต', text: 'พระอาทิตย์ตกที่หาดกะตะสวยมาก แนะนำให้มาก่อน 17:30', likeCount: 42, hasImage: true, createdAt: mockNow().subtract(const Duration(hours: 3))),
    Post(id: 2, authorId: 'm_pim', type: 'tip', destination: 'เชียงใหม่', text: 'ขึ้นดอยสุเทพช่วงเช้า อากาศเย็นและคนน้อย', likeCount: 18, hasImage: false, createdAt: mockNow().subtract(const Duration(hours: 9))),
    Post(id: 3, authorId: 'm_art', type: 'question', destination: 'กระบี่', text: 'ใครเคยไปไร่เลย์ช่วงหน้าฝนบ้าง เรือออกไหม?', likeCount: 5, hasImage: false, createdAt: mockNow().subtract(const Duration(days: 1))),
    Post(id: 4, authorId: 'm_nok', type: 'trip', destination: 'เกาะสมุย', text: 'แพลน 3 วัน 2 คืน งบ 8,000 แชร์ให้ครับ', likeCount: 27, hasImage: true, createdAt: mockNow().subtract(const Duration(days: 2)), sharedDays: 3),
    Post(id: 5, authorId: 'm_lek', type: 'story', destination: 'กรุงเทพฯ', text: 'สตรีทฟู้ดประตูผีคุ้มค่ามาก ไปตอนค่ำ', likeCount: 61, hasImage: true, createdAt: mockNow().subtract(const Duration(days: 3))),
  ];
  final Set<int> _liked = {}, _saved = {};
  final Map<int, List<Comment>> _comments = {};
  int _nextTrip = 1, _nextReview = 1, _nextPost = 6, _nextComment = 1;
  late final List<Group> _groups = [
    const Group(id: 1, name: 'สายทะเลอันดามัน', description: 'แชร์ที่เที่ยวและร้านอาหารฝั่งอันดามัน', destination: 'ภูเก็ต', memberCount: 2, rules: ['สุภาพและให้เกียรติกัน', 'ห้ามโฆษณาโดยไม่ได้รับอนุญาต']),
    const Group(id: 2, name: 'เที่ยวเหนือ', description: 'ดอย ธรรมชาติ และคาเฟ่ภาคเหนือ', destination: 'เชียงใหม่', memberCount: 1, rules: ['สุภาพและให้เกียรติกัน']),
    const Group(id: 3, name: 'สตรีทฟู้ดกรุงเทพฯ', description: 'ของกินริมทางที่ต้องลอง', destination: 'กรุงเทพฯ', memberCount: 1, rules: ['รีวิวตามจริง']),
  ];

  Future<T> _e<T>(T Function() f) async {
    if (mockLatency > Duration.zero) await Future<void>.delayed(mockLatency);
    if (!mockSignedIn) throw const ApiException(status: 401, code: 'AUTH_UNAUTHENTICATED', title: 'Unauthorized');
    return f();
  }

  ApiException _invalid(String field, String msg) =>
      ApiException(status: 422, code: 'VALIDATION_FAILED', title: 'Validation failed', errors: [FieldError(field, msg)]);

  @override
  Future<UserSettings> settings() => _e(() => _settings);

  @override
  Future<UserSettings> updateSettings(UserSettings s) => _e(() {
        if (!const {'light', 'dark', 'system'}.contains(s.theme)) throw _invalid('theme', 'ธีมไม่ถูกต้อง');
        return _settings = s;
      });

  @override
  Future<List<Coupon>> coupons() => _e(() => List.of(_coupons));

  @override
  Future<double> applyCoupon(String code, double bookingTotal) => _e(() {
        final c = _coupons.where((e) => e.code == code.toUpperCase());
        if (c.isEmpty) throw const ApiException(status: 404, code: 'NOT_FOUND', title: 'Not Found');
        final cp = c.first;
        if (!cp.usable) throw _invalid('code', 'คูปองนี้ใช้ไม่ได้');
        if (bookingTotal < cp.minSpend) throw _invalid('code', 'ยอดขั้นต่ำ ${cp.minSpend.toStringAsFixed(0)} บาท');
        final pct = cp.code == 'WELCOME10' ? bookingTotal * 0.10 : cp.maxDiscount;
        return pct > cp.maxDiscount ? cp.maxDiscount : pct;
      });

  @override
  Future<List<AppNotification>> notifications() => _e(() => List.of(_notifs)..sort((a, b) => b.createdAt.compareTo(a.createdAt)));

  @override
  Future<void> markNotificationRead(int id) => _e(() {
        final i = _notifs.indexWhere((n) => n.id == id);
        if (i < 0) throw const ApiException(status: 404, code: 'NOT_FOUND', title: 'Not Found');
        _notifs[i] = _notifs[i].asRead();
      });

  @override
  Future<void> markAllNotificationsRead() => _e(() {
        for (var i = 0; i < _notifs.length; i++) {
          _notifs[i] = _notifs[i].asRead();
        }
      });

  @override
  Future<List<SavedTrip>> savedTrips() => _e(() => List.of(_trips));

  @override
  Future<SavedTrip> saveTrip({required String destination, required int days, required int travelers, required double budget, ItineraryResult? itinerary, String source = 'ai', String name = '', String startDate = ''}) => _e(() {
        if (destination.trim().isEmpty) throw _invalid('destination', 'กรุณาระบุจุดหมาย');
        final maxDays = source == 'manual' ? 60 : 14;
        if (days < 1 || days > maxDays) throw _invalid('days', 'จำนวนวันต้องอยู่ระหว่าง 1–$maxDays');
        if (name.trim().length > 120) throw _invalid('name', 'ชื่อทริปยาวเกิน 120 ตัวอักษร');
        if (startDate.isNotEmpty && !RegExp(r'^\d{4}-\d{2}-\d{2}$').hasMatch(startDate)) throw _invalid('startDate', 'วันที่ไม่ถูกต้อง');
        // Same rule as the API: stored days are numbered 1..n in order.
        final it = itinerary == null
            ? null
            : ItineraryResult(days: [for (var i = 0; i < itinerary.days.length; i++) ItineraryDay(day: i + 1, title: itinerary.days[i].title, items: itinerary.days[i].items)], budget: itinerary.budget);
        final t = SavedTrip(
            id: _nextTrip++, name: name.trim(), startDate: startDate, destination: destination, days: days, travelers: travelers, budget: budget, source: source, itinerary: it);
        _trips.insert(0, t);
        return t;
      });

  SavedTrip _tripById(int id) =>
      _trips.firstWhere((t) => t.id == id, orElse: () => throw const ApiException(status: 404, code: 'NOT_FOUND', title: 'Not Found'));

  @override
  Future<SavedTrip> savedTrip(int id) => _e(() => _tripById(id));

  @override
  Future<void> deleteTrip(int id) => _e(() {
        _trips.remove(_tripById(id));
      });

  static final _clock = RegExp(r'^([01]\d|2[0-3]):[0-5]\d$');

  @override
  Future<SavedTrip> addTripItem(int tripId, {required int day, required String text, String time = '', String endTime = '', String place = ''}) => _e(() {
        final t = _tripById(tripId);
        final txt = text.trim();
        if (txt.isEmpty || txt.length > 200) throw _invalid('text', 'กรุณาระบุชื่อกิจกรรม (ไม่เกิน 200 ตัวอักษร)');
        if (time.isNotEmpty && !_clock.hasMatch(time)) throw _invalid('time', 'เวลาไม่ถูกต้อง');
        if (endTime.isNotEmpty && (!_clock.hasMatch(endTime) || time.isEmpty || endTime.compareTo(time) < 0)) {
          throw _invalid('endTime', 'เวลาสิ้นสุดต้องไม่ก่อนเวลาเริ่ม');
        }
        if (day < 1 || day > t.days) throw _invalid('day', 'วันต้องอยู่ระหว่าง 1–${t.days}');
        final item = ItineraryItem(time: time, endTime: endTime, text: txt, place: place.trim());
        final days = [...?t.itinerary?.days];
        final at = days.indexWhere((d) => d.day == day);
        if (at >= 0) {
          days[at] = ItineraryDay(day: day, title: days[at].title, items: [...days[at].items, item]);
        } else {
          final pos = days.indexWhere((d) => d.day > day);
          days.insert(pos < 0 ? days.length : pos, ItineraryDay(day: day, title: 'วันที่ $day', items: [item]));
        }
        final updated = t.copyWith(itinerary: ItineraryResult(days: days, budget: t.itinerary?.budget ?? const []));
        _trips[_trips.indexOf(t)] = updated;
        return updated;
      });

  @override
  Future<ItineraryJob> planItinerary(ItineraryRequest req) => _e(() {
        if (req.destination.trim().isEmpty) throw _invalid('destination', 'กรุณาระบุจุดหมาย');
        if (req.days < 1 || req.days > 14) throw _invalid('days', 'จำนวนวันต้องอยู่ระหว่าง 1–14');
        if (req.budget <= 0) throw _invalid('budget', 'งบประมาณต้องมากกว่า 0');
        const slots = [
          ['09:00', 'เช้า: เที่ยวชมจุดเด่น'],
          ['13:00', 'กลางวัน: อาหารท้องถิ่น'],
          ['16:00', 'บ่าย: คาเฟ่และช้อปปิ้ง'],
          ['19:00', 'เย็น: ชมวิวและอาหารค่ำ'],
        ];
        final days = [
          for (var d = 1; d <= req.days; d++)
            ItineraryDay(title: 'วันที่ $d · ${req.destination}', items: [for (final s in slots) ItineraryItem(time: s[0], text: s[1], place: req.destination)]),
        ];
        final b = req.budget;
        return ItineraryJob(
          jobId: 'job_mock',
          status: 'completed',
          degraded: true,
          result: ItineraryResult(days: days, budget: [BudgetLine('ที่พัก', b * 0.4), BudgetLine('อาหาร', b * 0.25), BudgetLine('เดินทาง', b * 0.2), BudgetLine('กิจกรรม', b * 0.15)]),
        );
      });

  @override
  Future<List<Review>> myReviews() => _e(() => List.of(_reviews));

  @override
  Future<Review> createReview({required int listingId, required int rating, required String comment}) => _e(() {
        if (rating < 1 || rating > 5) throw _invalid('rating', 'คะแนนต้องอยู่ระหว่าง 1–5');
        if (comment.trim().isEmpty) throw _invalid('comment', 'กรุณาเขียนความคิดเห็น');
        final l = kMockListings.where((e) => e['id'] == listingId);
        if (l.isEmpty) throw _invalid('listingId', 'ไม่พบรายการ');
        final r = Review(id: _nextReview++, itemName: l.first['name'] as String, itemType: l.first['type'] as String, rating: rating, comment: comment, createdAt: mockNow());
        _reviews.insert(0, r);
        return r;
      });

  @override
  Future<List<SupportTicket>> tickets() => _e(() => mockPortal.ticketsOf(mockUser.id));

  @override
  Future<SupportTicket> createTicket({required String subject, required String message}) => _e(() {
        if (subject.trim().isEmpty) throw _invalid('subject', 'กรุณาระบุหัวข้อ');
        if (subject.length > 120) throw _invalid('subject', 'หัวข้อยาวเกิน 120 ตัวอักษร');
        if (message.trim().isEmpty) throw _invalid('message', 'กรุณาระบุข้อความ');
        return mockPortal.addTicket(mockUser, subject.trim(), message.trim());
      });

  @override
  Future<List<Post>> feed({String mode = 'all', String? destination}) => _e(() {
        Iterable<Post> l = _posts;
        if (mode == 'following') l = l.where((p) => p.authorId == 'm_nok' || p.authorId == 'm_pim');
        if (destination != null && destination.isNotEmpty) l = l.where((p) => p.destination == destination);
        return l.map(_view).toList();
      });

  @override
  Future<LikeResult> toggleLike(int postId) => _e(() {
        final i = _posts.indexWhere((p) => p.id == postId);
        if (i < 0) throw const ApiException(status: 404, code: 'NOT_FOUND', title: 'Not Found');
        final liked = _liked.add(postId);
        if (!liked) _liked.remove(postId);
        final p = _posts[i];
        final count = p.likeCount + (liked ? 1 : -1);
        _posts[i] = p.withLike(liked, count);
        return LikeResult(liked, count);
      });

  Post _view(Post p) => p.copyWith(liked: _liked.contains(p.id), saved: _saved.contains(p.id), commentCount: (_comments[p.id] ?? const []).length);

  ApiException get _notFound => const ApiException(status: 404, code: 'NOT_FOUND', title: 'Not Found');

  @override
  Future<bool> toggleSave(int postId) => _e(() {
        if (!_posts.any((p) => p.id == postId)) throw _notFound;
        final saved = _saved.add(postId);
        if (!saved) _saved.remove(postId);
        return saved;
      });

  @override
  Future<Post> createPost({required String type, required String destination, required String text, int? groupId}) => _e(() {
        final t = text.trim();
        if (!const {'story', 'tip', 'question'}.contains(type)) throw _invalid('type', 'ประเภทไม่ถูกต้อง');
        if (t.runes.length < 10 || t.runes.length > 500) throw _invalid('text', 'ข้อความต้องยาว 10–500 ตัวอักษร');
        if (groupId != null && !_groups.any((g) => g.id == groupId)) throw _invalid('groupId', 'ไม่พบกลุ่ม');
        final p = Post(id: _nextPost++, authorId: 'm_1', authorName: 'สวัสดี อ.', type: type, destination: destination, text: t, likeCount: 0, hasImage: false, createdAt: mockNow(), groupId: groupId);
        _posts.insert(0, p);
        return _view(p);
      });

  @override
  Future<PostDetail> postDetail(int postId) => _e(() {
        final i = _posts.indexWhere((p) => p.id == postId);
        if (i < 0) throw _notFound;
        return PostDetail(_view(_posts[i]), List.of(_comments[postId] ?? const []));
      });

  @override
  Future<Comment> addComment(int postId, String text) => _e(() {
        if (!_posts.any((p) => p.id == postId)) throw _notFound;
        final t = text.trim();
        if (t.isEmpty || t.runes.length > 1000) throw _invalid('text', 'ความคิดเห็นต้องยาว 1–1000 ตัวอักษร');
        final c = Comment(id: _nextComment++, authorId: 'm_1', authorName: 'สวัสดี อ.', text: t, createdAt: mockNow());
        (_comments[postId] ??= []).add(c);
        return c;
      });

  @override
  Future<List<Group>> groups() => _e(() => List.of(_groups));

  @override
  Future<Group> group(int id) => _e(() {
        final i = _groups.indexWhere((g) => g.id == id);
        if (i < 0) throw _notFound;
        return _groups[i];
      });

  @override
  Future<bool> toggleGroup(int id) => _e(() {
        final i = _groups.indexWhere((g) => g.id == id);
        if (i < 0) throw _notFound;
        final g = _groups[i];
        _groups[i] = g.copyWith(joined: !g.joined, memberCount: g.memberCount + (g.joined ? -1 : 1));
        return _groups[i].joined;
      });
}
