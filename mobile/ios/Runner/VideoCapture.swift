import AVFoundation
import Flutter
import UIKit
import UniformTypeIdentifiers

/// Records the back camera into fragmented MP4: one init segment and media
/// segments of about `segmentSeconds`, each written to disk and announced on
/// the event channel with its start on the wall clock, so it lines up with
/// GPS readings taken at the same moment.
final class VideoCapturePlugin: NSObject, FlutterStreamHandler {
  private let camera = Camera()
  private var sink: FlutterEventSink?

  static func register(with registrar: FlutterPluginRegistrar) {
    let plugin = VideoCapturePlugin()
    FlutterMethodChannel(name: "mapache/video", binaryMessenger: registrar.messenger())
      .setMethodCallHandler(plugin.handle)
    FlutterEventChannel(name: "mapache/video/events", binaryMessenger: registrar.messenger())
      .setStreamHandler(plugin)
    registrar.register(CameraPreviewFactory(session: plugin.camera.session), withId: "mapache/camera-preview")
    plugin.camera.onEvent = { [weak plugin] event in
      DispatchQueue.main.async { plugin?.sink?(event) }
    }
  }

  func onListen(withArguments arguments: Any?, eventSink events: @escaping FlutterEventSink) -> FlutterError? {
    sink = events
    return nil
  }

  func onCancel(withArguments arguments: Any?) -> FlutterError? {
    sink = nil
    return nil
  }

  private func handle(_ call: FlutterMethodCall, result: @escaping FlutterResult) {
    let args = call.arguments as? [String: Any] ?? [:]
    switch call.method {
    case "capabilities":
      result(camera.capabilities())
    case "requestAccess":
      let media: AVMediaType = args["media"] as? String == "audio" ? .audio : .video
      AVCaptureDevice.requestAccess(for: media) { granted in
        DispatchQueue.main.async { result(granted) }
      }
    case "configure":
      guard let width = args["width"] as? Int, let height = args["height"] as? Int, let fps = args["fps"] as? Int else {
        result(FlutterError(code: "bad_args", message: "width, height and fps are required", details: nil))
        return
      }
      let audio = args["audio"] as? Bool ?? false
      let lens = args["camera"] as? String ?? Camera.defaultLens
      let stabilize = args["stabilize"] as? Bool ?? true
      camera.configure(lens: lens, width: width, height: height, fps: fps, audio: audio, stabilize: stabilize) { error in
        DispatchQueue.main.async { result(error.map { FlutterError(code: "configure", message: $0, details: nil) }) }
      }
    case "release":
      camera.release()
      result(nil)
    case "start":
      guard let dir = args["dir"] as? String else {
        result(FlutterError(code: "bad_args", message: "dir is required", details: nil))
        return
      }
      camera.start(directory: URL(fileURLWithPath: dir), orientation: Self.interfaceOrientation()) { error in
        DispatchQueue.main.async { result(error.map { FlutterError(code: "start", message: $0, details: nil) }) }
      }
    case "startLive":
      guard let url = args["url"] as? String, let token = args["token"] as? String else {
        result(FlutterError(code: "bad_args", message: "url and token are required", details: nil))
        return
      }
      camera.startLive(url: url, token: token)
      result(nil)
    case "stopLive":
      camera.stopLive { DispatchQueue.main.async { result(nil) } }
    case "resume":
      guard let dir = args["dir"] as? String else {
        result(FlutterError(code: "bad_args", message: "dir is required", details: nil))
        return
      }
      camera.resume(directory: URL(fileURLWithPath: dir)) { error in
        DispatchQueue.main.async { result(error.map { FlutterError(code: "resume", message: $0, details: nil) }) }
      }
    case "stop":
      camera.stop { endedAtUS in
        DispatchQueue.main.async { result(endedAtUS.map { NSNumber(value: $0) }) }
      }
    default:
      result(FlutterMethodNotImplemented)
    }
  }

  private static func interfaceOrientation() -> UIInterfaceOrientation {
    UIApplication.shared.connectedScenes
      .compactMap { ($0 as? UIWindowScene)?.interfaceOrientation }
      .first ?? .portrait
  }
}

final class Camera: NSObject, AVCaptureVideoDataOutputSampleBufferDelegate, AVCaptureAudioDataOutputSampleBufferDelegate,
  AVAssetWriterDelegate
{
  static let segmentSeconds: Int32 = 6
  static let frameRates = [24, 25, 30, 60, 120, 240]

  let session = AVCaptureSession()
  var onEvent: (([String: Any]) -> Void)?

  private let sessionQueue = DispatchQueue(label: "racing.mapache.camera.session")
  private let sampleQueue = DispatchQueue(label: "racing.mapache.camera.samples")
  private let output = AVCaptureVideoDataOutput()
  private let audioOutput = AVCaptureAudioDataOutput()
  private var input: AVCaptureDeviceInput?
  private var audioInput: AVCaptureDeviceInput?
  private var recording = false

  // Touched only on sampleQueue.
  private var armed = false
  private var stopping = false
  private var fps = 30
  private var writer: AVAssetWriter?
  private var writerInput: AVAssetWriterInput?
  private var writerAudio: AVAssetWriterInput?
  private var withAudio = false
  private var sessionStart = CMTime.invalid
  private var lastEnd = CMTime.invalid
  private var live: LiveStream?

  // Read by the writer's delegate, which runs on a queue of its own.
  private let segmentLock = NSLock()
  private var directory: URL?
  private var nextSeq = 0
  private var wallOffsetUS: Int64 = 0

  static let defaultLens = "wide"
  static let configured = Notification.Name("racing.mapache.camera.configured")

  /// The back cameras by the name the app uses for them, widest first.
  private static let lenses: [(id: String, type: AVCaptureDevice.DeviceType)] = [
    ("ultraWide", .builtInUltraWideCamera),
    ("wide", .builtInWideAngleCamera),
    ("telephoto", .builtInTelephotoCamera),
  ]

  private static func device(_ lens: String) -> AVCaptureDevice? {
    guard let type = lenses.first(where: { $0.id == lens })?.type else { return nil }
    return AVCaptureDevice.default(type, for: .video, position: .back)
  }

  override init() {
    super.init()
    session.automaticallyConfiguresApplicationAudioSession = false
    let center = NotificationCenter.default
    center.addObserver(self, selector: #selector(interrupted), name: AVCaptureSession.wasInterruptedNotification, object: session)
    center.addObserver(self, selector: #selector(interrupted), name: UIApplication.didEnterBackgroundNotification, object: nil)
  }

  private var codec: AVVideoCodecType {
    output.availableVideoCodecTypesForAssetWriter(writingTo: .mp4).contains(.hevc) ? .hevc : .h264
  }

  private static func access(_ media: AVMediaType) -> String {
    switch AVCaptureDevice.authorizationStatus(for: media) {
    case .authorized: "authorized"
    case .notDetermined: "notDetermined"
    case .restricted: "restricted"
    default: "denied"
    }
  }

  func capabilities() -> [String: Any] {
    [
      "access": Self.access(.video),
      "microphone": Self.access(.audio),
      "codec": codec == .hevc ? "hevc" : "h264",
      "formats": Self.lenses.flatMap { lens -> [[String: Any]] in
        guard let device = Self.device(lens.id) else { return [] }
        return Self.formats(of: device).map { format in format.merging(["camera": lens.id]) { current, _ in current } }
      },
    ]
  }

  /// Each 8-bit resolution once, with the standard frame rates it reaches.
  private static func formats(of device: AVCaptureDevice) -> [[String: Any]] {
    var best: [String: (width: Int32, height: Int32, maxFps: Double)] = [:]
    for format in device.formats where isEightBit(format) {
      let dims = CMVideoFormatDescriptionGetDimensions(format.formatDescription)
      let maxFps = format.videoSupportedFrameRateRanges.map(\.maxFrameRate).max() ?? 0
      let key = "\(dims.width)x\(dims.height)"
      if maxFps > best[key]?.maxFps ?? 0 { best[key] = (dims.width, dims.height, maxFps) }
    }
    return best.values
      .sorted { $0.width * $0.height > $1.width * $1.height }
      .map { f in
        [
          "width": Int(f.width),
          "height": Int(f.height),
          "fps": frameRates.filter { Double($0) <= f.maxFps + 0.01 },
        ]
      }
      .filter { !($0["fps"] as! [Int]).isEmpty }
  }

  private static func isEightBit(_ format: AVCaptureDevice.Format) -> Bool {
    let subtype = CMFormatDescriptionGetMediaSubType(format.formatDescription)
    return subtype == kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange
      || subtype == kCVPixelFormatType_420YpCbCr8BiPlanarFullRange
  }

  func configure(
    lens: String, width: Int, height: Int, fps: Int, audio: Bool, stabilize: Bool, done: @escaping (String?) -> Void
  ) {
    sessionQueue.async { [self] in
      guard !recording else { return done("Stop recording before changing the camera format.") }
      guard let device = Self.device(lens) else { return done("This phone does not have that camera.") }
      let format = device.formats.first { format in
        let dims = CMVideoFormatDescriptionGetDimensions(format.formatDescription)
        return Self.isEightBit(format) && Int(dims.width) == width && Int(dims.height) == height
          && format.videoSupportedFrameRateRanges.contains { Double(fps) >= $0.minFrameRate && Double(fps) <= $0.maxFrameRate + 0.01 }
      }
      guard let format else { return done("The camera cannot record \(width)×\(height) at \(fps) fps.") }

      session.beginConfiguration()
      let error = attach(device, format: format, fps: fps) ?? attachMicrophone(audio)
      session.commitConfiguration()
      if let error { return done(error) }
      if let connection = output.connection(with: .video), connection.isVideoStabilizationSupported {
        connection.preferredVideoStabilizationMode = stabilize ? Self.stabilization(for: format) : .off
      }
      sampleQueue.async {
        self.fps = fps
        self.withAudio = audio
      }
      if !session.isRunning { session.startRunning() }
      DispatchQueue.main.async { NotificationCenter.default.post(name: Self.configured, object: nil) }
      done(nil)
    }
  }

  private func attach(_ device: AVCaptureDevice, format: AVCaptureDevice.Format, fps: Int) -> String? {
    session.sessionPreset = .inputPriority
    if let current = input, current.device.uniqueID != device.uniqueID {
      session.removeInput(current)
      input = nil
    }
    if input == nil {
      do {
        let deviceInput = try AVCaptureDeviceInput(device: device)
        guard session.canAddInput(deviceInput) else { return "The camera is in use." }
        session.addInput(deviceInput)
        input = deviceInput
      } catch {
        return error.localizedDescription
      }
    }
    if !session.outputs.contains(output) {
      output.videoSettings = [kCVPixelBufferPixelFormatTypeKey as String: kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange]
      output.setSampleBufferDelegate(self, queue: sampleQueue)
      guard session.canAddOutput(output) else { return "The camera cannot record video." }
      session.addOutput(output)
    }
    do {
      try device.lockForConfiguration()
      device.activeFormat = format
      let frame = CMTime(value: 1, timescale: CMTimeScale(fps))
      device.activeVideoMinFrameDuration = frame
      device.activeVideoMaxFrameDuration = frame
      device.unlockForConfiguration()
    } catch {
      return error.localizedDescription
    }
    return nil
  }

  private static func stabilization(for format: AVCaptureDevice.Format) -> AVCaptureVideoStabilizationMode {
    let modes: [AVCaptureVideoStabilizationMode] = [.cinematicExtended, .cinematic, .standard]
    return modes.first { format.isVideoStabilizationModeSupported($0) } ?? .off
  }

  private func attachMicrophone(_ on: Bool) -> String? {
    guard on else {
      if let audioInput { session.removeInput(audioInput) }
      audioInput = nil
      if session.outputs.contains(audioOutput) { session.removeOutput(audioOutput) }
      return nil
    }
    if let error = Self.mixWithOtherAudio() { return error }
    if audioInput == nil {
      guard let mic = AVCaptureDevice.default(for: .audio) else { return "This phone has no microphone." }
      do {
        let micInput = try AVCaptureDeviceInput(device: mic)
        guard session.canAddInput(micInput) else { return "The microphone is in use." }
        session.addInput(micInput)
        audioInput = micInput
      } catch {
        return error.localizedDescription
      }
    }
    if !session.outputs.contains(audioOutput) {
      audioOutput.setSampleBufferDelegate(self, queue: sampleQueue)
      guard session.canAddOutput(audioOutput) else { return "The microphone cannot record." }
      session.addOutput(audioOutput)
    }
    return nil
  }

  /// The capture session's own audio setup interrupts music and navigation
  /// playing in other apps, so the microphone records alongside them instead.
  /// Other apps keep the speaker and Bluetooth audio rather than being moved
  /// to the earpiece, which recording would otherwise do.
  private static func mixWithOtherAudio() -> String? {
    do {
      let audio = AVAudioSession.sharedInstance()
      try audio.setCategory(
        .playAndRecord, mode: .videoRecording, options: [.mixWithOthers, .defaultToSpeaker, .allowBluetoothA2DP])
      try audio.setActive(true)
      return nil
    } catch {
      return "The microphone could not start: \(error.localizedDescription)"
    }
  }

  private func locked<T>(_ body: () -> T) -> T {
    segmentLock.lock()
    defer { segmentLock.unlock() }
    return body()
  }

  func release() {
    sessionQueue.async { [self] in
      if !recording && session.isRunning { session.stopRunning() }
    }
  }

  func start(directory: URL, orientation: UIInterfaceOrientation, done: @escaping (String?) -> Void) {
    sessionQueue.async { [self] in
      guard session.isRunning else { return done("The camera is not running.") }
      guard !recording else { return done("Already recording.") }
      do {
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
      } catch {
        return done(error.localizedDescription)
      }
      if let connection = output.connection(with: .video) { Self.rotate(connection, to: orientation) }
      writeInto(directory)
      recording = true
      sampleQueue.async {
        self.stopping = false
        self.arm()
        done(nil)
      }
    }
  }

  /// Carries on recording into a new video in `directory` after a pause.
  /// The writer starts with the first frame, once the camera is back.
  func resume(directory: URL, done: @escaping (String?) -> Void) {
    sessionQueue.async { [self] in
      guard recording else { return done("Not recording.") }
      do {
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
      } catch {
        return done(error.localizedDescription)
      }
      writeInto(directory)
      sampleQueue.async {
        if !self.stopping { self.arm() }
        done(nil)
      }
    }
  }

  private func writeInto(_ directory: URL) {
    let clock = session.synchronizationClock ?? CMClockGetHostTimeClock()
    let wallUS = Int64(Date().timeIntervalSince1970 * 1_000_000)
    let clockUS = Int64(CMTimeGetSeconds(CMClockGetTime(clock)) * 1_000_000)
    locked {
      self.directory = directory
      nextSeq = 0
      wallOffsetUS = wallUS - clockUS
    }
  }

  private func arm() {
    writer = nil
    writerInput = nil
    writerAudio = nil
    sessionStart = .invalid
    lastEnd = .invalid
    armed = true
  }

  /// iOS stops the camera while the app is in the background, or while
  /// another app or a call holds it. Frames resuming after that would leave
  /// a hole inside one segment, so the video ends here with its last
  /// segment sealed, and the app carries on in a new one with `resume`.
  @objc private func interrupted(_ notification: Notification) {
    sampleQueue.async { [self] in
      guard armed else { return }
      armed = false
      let paused: (Int64?) -> Void = { endedAtUS in
        var event: [String: Any] = ["type": "paused"]
        if let endedAtUS { event["ended_at_us"] = NSNumber(value: endedAtUS) }
        self.onEvent?(event)
      }
      guard let writer, writer.status == .writing, let writerInput else {
        self.writer = nil
        return paused(nil)
      }
      let end = lastEnd
      writerInput.markAsFinished()
      writerAudio?.markAsFinished()
      self.writer = nil
      self.writerInput = nil
      self.writerAudio = nil
      writer.finishWriting {
        paused(writer.status == .completed && end.isValid ? self.wallUS(end) : nil)
      }
    }
  }

  /// Streams the frames being recorded to LiveKit until `stopLive` or `stop`.
  func startLive(url: String, token: String) {
    let stream = LiveStream()
    stream.onState = { [weak self] state, message in
      var event: [String: Any] = ["type": "live", "state": state]
      if let message { event["message"] = message }
      self?.onEvent?(event)
    }
    sampleQueue.async { [self] in
      let previous = live
      live = stream
      Task {
        await previous?.stop()
        await stream.start(url: url, token: token)
      }
    }
  }

  func stopLive(done: @escaping () -> Void) {
    sampleQueue.async { [self] in
      let stream = live
      live = nil
      Task {
        await stream?.stop()
        done()
      }
    }
  }

  /// Finishes the writer, which hands over the last segment first, and
  /// returns the end of the last frame on the wall clock.
  func stop(done: @escaping (Int64?) -> Void) {
    sampleQueue.async { [self] in
      armed = false
      stopping = true
      if let stream = live {
        live = nil
        Task { await stream.stop() }
      }
      let finish: (Int64?) -> Void = { endedAtUS in
        self.sessionQueue.async {
          self.recording = false
          self.session.beginConfiguration()
          _ = self.attachMicrophone(false)
          self.session.commitConfiguration()
        }
        done(endedAtUS)
      }
      guard let writer, writer.status == .writing, let writerInput else { return finish(nil) }
      let end = lastEnd
      writerInput.markAsFinished()
      writerAudio?.markAsFinished()
      writer.finishWriting {
        if writer.status == .failed { self.fail(writer.error) }
        finish(end.isValid ? self.wallUS(end) : nil)
      }
      self.writer = nil
      self.writerInput = nil
      self.writerAudio = nil
    }
  }

  func captureOutput(_ output: AVCaptureOutput, didOutput sampleBuffer: CMSampleBuffer, from connection: AVCaptureConnection) {
    guard armed else { return }
    let pts = CMSampleBufferGetPresentationTimeStamp(sampleBuffer)
    if output === audioOutput {
      // Audio waits for the first video frame, which starts the writer.
      guard let writer, writer.status == .writing, let writerAudio, sessionStart.isValid, pts >= sessionStart else { return }
      if writerAudio.isReadyForMoreMediaData { writerAudio.append(sampleBuffer) }
      return
    }
    live?.send(sampleBuffer)
    if writer == nil {
      guard let pixels = CMSampleBufferGetImageBuffer(sampleBuffer) else { return }
      startWriter(width: CVPixelBufferGetWidth(pixels), height: CVPixelBufferGetHeight(pixels), at: pts)
    }
    guard let writer, writer.status == .writing, let writerInput else {
      if let writer, writer.status == .failed {
        armed = false
        fail(writer.error)
      }
      return
    }
    if writerInput.isReadyForMoreMediaData, writerInput.append(sampleBuffer) {
      let duration = CMSampleBufferGetDuration(sampleBuffer)
      lastEnd = duration.isValid ? pts + duration : pts + CMTime(value: 1, timescale: CMTimeScale(fps))
    }
  }

  private func startWriter(width: Int, height: Int, at start: CMTime) {
    let codec = codec
    let bitsPerPixel = codec == .hevc ? 0.06 : 0.1
    let bitRate = min(max(Double(width * height * fps) * bitsPerPixel, 1_000_000), 50_000_000)
    let writer = AVAssetWriter(contentType: UTType(AVFileType.mp4.rawValue)!)
    writer.outputFileTypeProfile = .mpeg4AppleHLS
    writer.preferredOutputSegmentInterval = CMTime(value: CMTimeValue(Self.segmentSeconds), timescale: 1)
    writer.initialSegmentStartTime = start
    writer.delegate = self
    let input = AVAssetWriterInput(mediaType: .video, outputSettings: [
      AVVideoCodecKey: codec,
      AVVideoWidthKey: width,
      AVVideoHeightKey: height,
      AVVideoCompressionPropertiesKey: [
        AVVideoAverageBitRateKey: Int(bitRate),
        AVVideoExpectedSourceFrameRateKey: fps,
        AVVideoMaxKeyFrameIntervalDurationKey: 1.0,
        AVVideoAllowFrameReorderingKey: false,
      ],
    ])
    input.expectsMediaDataInRealTime = true
    guard writer.canAdd(input) else {
      armed = false
      return emitError("The phone cannot encode \(width)×\(height) video.")
    }
    writer.add(input)
    var audio: AVAssetWriterInput?
    if withAudio {
      let audioInput = AVAssetWriterInput(mediaType: .audio, outputSettings: [
        AVFormatIDKey: kAudioFormatMPEG4AAC,
        AVNumberOfChannelsKey: 1,
        AVSampleRateKey: 48_000,
        AVEncoderBitRateKey: 96_000,
      ])
      audioInput.expectsMediaDataInRealTime = true
      if writer.canAdd(audioInput) {
        writer.add(audioInput)
        audio = audioInput
      } else {
        emitError("The phone cannot encode audio, so this video has none.")
      }
    }
    guard writer.startWriting() else {
      armed = false
      return fail(writer.error)
    }
    writer.startSession(atSourceTime: start)
    self.writer = writer
    writerInput = input
    writerAudio = audio
    sessionStart = start
    onEvent?([
      "type": "started",
      "codec": codec == .hevc ? "hevc" : "h264",
      "audio": audio != nil,
      "width": width,
      "height": height,
      "started_at_us": NSNumber(value: wallUS(start)),
    ])
  }

  func assetWriter(
    _ writer: AVAssetWriter,
    didOutputSegmentData segmentData: Data,
    segmentType: AVAssetSegmentType,
    segmentReport: AVAssetSegmentReport?
  ) {
    let (directory, seq): (URL?, Int) = locked {
      guard segmentType == .separable else { return (self.directory, -1) }
      defer { nextSeq += 1 }
      return (self.directory, nextSeq)
    }
    guard let directory else { return }
    let name = segmentType == .initialization ? "init.mp4" : String(format: "%08d.m4s", seq)
    let url = directory.appendingPathComponent(name)
    do {
      try segmentData.write(to: url, options: .atomic)
    } catch {
      return emitError("Could not save video: \(error.localizedDescription)")
    }
    if segmentType == .initialization {
      onEvent?(["type": "init", "path": url.path, "size_bytes": segmentData.count])
      return
    }
    guard let track = segmentReport?.trackReports.first(where: { $0.mediaType == .video }) else {
      return emitError("The camera wrote segment \(seq) without timing.")
    }
    onEvent?([
      "type": "segment",
      "seq": seq,
      "path": url.path,
      "size_bytes": segmentData.count,
      "started_at_us": NSNumber(value: wallUS(track.earliestPresentationTimeStamp)),
      "duration_us": NSNumber(value: Int64(CMTimeGetSeconds(track.duration) * 1_000_000)),
    ])
  }

  private func wallUS(_ time: CMTime) -> Int64 {
    let offset = locked { wallOffsetUS }
    return Int64(CMTimeGetSeconds(time) * 1_000_000) + offset
  }

  private func fail(_ error: Error?) {
    emitError("Video stopped: \(error?.localizedDescription ?? "the encoder failed")")
  }

  private func emitError(_ message: String) {
    onEvent?(["type": "error", "message": message])
  }

  static func rotate(_ connection: AVCaptureConnection, to orientation: UIInterfaceOrientation) {
    let angle: CGFloat = switch orientation {
    case .landscapeRight: 0
    case .landscapeLeft: 180
    case .portraitUpsideDown: 270
    default: 90
    }
    if connection.isVideoRotationAngleSupported(angle) { connection.videoRotationAngle = angle }
  }
}

final class CameraPreviewFactory: NSObject, FlutterPlatformViewFactory {
  private let session: AVCaptureSession

  init(session: AVCaptureSession) {
    self.session = session
  }

  func create(withFrame frame: CGRect, viewIdentifier viewId: Int64, arguments args: Any?) -> FlutterPlatformView {
    CameraPreview(session: session, frame: frame)
  }
}

final class CameraPreview: NSObject, FlutterPlatformView {
  private let preview: PreviewView

  init(session: AVCaptureSession, frame: CGRect) {
    preview = PreviewView(frame: frame)
    preview.previewLayer.session = session
    preview.previewLayer.videoGravity = .resizeAspectFill
  }

  func view() -> UIView { preview }
}

final class PreviewView: UIView {
  override class var layerClass: AnyClass { AVCaptureVideoPreviewLayer.self }

  var previewLayer: AVCaptureVideoPreviewLayer { layer as! AVCaptureVideoPreviewLayer }
  private var observer: NSObjectProtocol?

  override init(frame: CGRect) {
    super.init(frame: frame)
    // Switching lenses replaces the preview's connection, which starts unrotated.
    observer = NotificationCenter.default.addObserver(forName: Camera.configured, object: nil, queue: .main) {
      [weak self] _ in self?.rotatePreview()
    }
  }

  required init?(coder: NSCoder) {
    fatalError("init(coder:) is not used")
  }

  deinit {
    if let observer { NotificationCenter.default.removeObserver(observer) }
  }

  override func layoutSubviews() {
    super.layoutSubviews()
    rotatePreview()
  }

  private func rotatePreview() {
    if let orientation = window?.windowScene?.interfaceOrientation, let connection = previewLayer.connection {
      Camera.rotate(connection, to: orientation)
    }
  }
}
