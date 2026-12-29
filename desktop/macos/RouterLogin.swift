import CryptoKit
import Darwin
import Foundation

struct RouterTarget: Codable, Equatable {
  let host: String
  let port: Int
  let user: String

  private func digest(_ text: String) -> String {
    SHA256.hash(data: Data(text.utf8)).map { String(format: "%02x", $0) }.joined()
  }

  var hostID: String { digest("\(host.lowercased())|\(port)") }
  var accountID: String { digest("\(hostID)|\(user)") }
  var display: String { "\(user)@\(host.contains(":") ? "[\(host)]" : host):\(port)" }
}

struct RouterLogin {
  static let storage = URL.applicationSupportDirectory
    .appendingPathComponent("OpenWrt Home/Logins", isDirectory: true)
  let directory: URL
  let target: RouterTarget
  let pin: String
  private var vault: Vault {
    Vault(directory: directory, target: target, pin: pin, purpose: .login)
  }
  var file: URL { vault.file }
  var exists: Bool { vault.exists }
  private enum Failure: Error { case invalid }
  func read() throws -> String {
    var clear = try vault.open()
    defer { clear.resetBytes(in: clear.indices) }
    guard let password = String(data: clear, encoding: .utf8), !password.isEmpty
    else { throw Failure.invalid }
    return password
  }
  func save(_ password: String) throws {
    guard (1...512).contains(password.utf8.count),
      !password.utf8.contains(where: { [0, 10, 13].contains($0) })
    else { throw Failure.invalid }
    var clear = Data(password.utf8)
    defer { clear.resetBytes(in: clear.indices) }
    try vault.save(clear)
  }
  func forget() throws { try vault.forget() }
}

// Distinct purposes keep password records, manual snapshots and pre-removal
// safety copies mutually unreadable, even if a file is moved or renamed.
struct Vault {
  enum Purpose: String { case login, dns, service, previousDNS, previousService }
  static let recovery = URL.applicationSupportDirectory.appendingPathComponent(
    "OpenWrt Home/Recovery", isDirectory: true)
  let directory: URL
  let target: RouterTarget
  let pin: String
  let purpose: Purpose
  var serviceScope: String? = nil
  private let manager = FileManager.default
  private var context: Data {
    if purpose == .login {
      return Data("OpenWrt Home/v1/\(target.accountID)/\(pin)".utf8)
    }
    let key: String
    switch (purpose, serviceScope) {
    case (.service, let scope?): key = scope
    case (.previousService, let scope?): key = "previous" + scope.uppercased()
    default: key = purpose.rawValue
    }
    return Data("OpenWrt Home/recovery/v1/\(key)/\(target.accountID)/\(pin)".utf8)
  }
  var file: URL {
    let key =
      purpose == .login
      ? target.accountID : SHA256.hash(data: context).map { String(format: "%02x", $0) }.joined()
    return directory.appendingPathComponent(key + ".v1")
  }
  var timestamp: Double? {
    guard exists, let details = try? manager.attributesOfItem(atPath: file.path),
      let date = details[.modificationDate] as? Date
    else { return nil }
    return date.timeIntervalSince1970 * 1000
  }
  private enum Failure: Error { case invalid, unavailable, writeFailed }

  private struct Record: Codable {
    let version: Int
    let wrappedKey: Data
    let peer: Data
    let sealed: Data
  }

  var exists: Bool { manager.fileExists(atPath: file.path) }

  private func check(_ url: URL, type: FileAttributeType, mode: Int) throws {
    let details = try manager.attributesOfItem(atPath: url.path)
    guard details[.type] as? FileAttributeType == type,
      (details[.ownerAccountID] as? NSNumber)?.uint32Value == geteuid(),
      (details[.posixPermissions] as? NSNumber)?.intValue == mode
    else { throw Failure.invalid }
  }

  private func key(
    _ enclave: SecureEnclave.P256.KeyAgreement.PrivateKey,
    _ peer: P256.KeyAgreement.PublicKey
  ) throws -> SymmetricKey {
    let secret = try enclave.sharedSecretFromKeyAgreement(with: peer)
    return secret.hkdfDerivedSymmetricKey(
      using: SHA256.self, salt: context,
      sharedInfo: peer.x963Representation, outputByteCount: 32)
  }

  private var recoveryLimit: Int {
    (purpose == .dns || purpose == .previousDNS) ? 3 * 1024 * 1024 : 96 * 1024
  }

  private func decode(_ url: URL) throws -> Data {
    try check(directory, type: .typeDirectory, mode: 0o700)
    try check(url, type: .typeRegular, mode: 0o600)
    guard let size = try url.resourceValues(forKeys: [.fileSizeKey]).fileSize,
      (1...(purpose == .login ? 16384 : 2 * recoveryLimit)).contains(size)
    else { throw Failure.invalid }
    let record = try JSONDecoder().decode(Record.self, from: Data(contentsOf: url))
    guard record.version == 1 else { throw Failure.invalid }
    let enclave = try SecureEnclave.P256.KeyAgreement.PrivateKey(
      dataRepresentation: record.wrappedKey)
    let peer = try P256.KeyAgreement.PublicKey(x963Representation: record.peer)
    let box = try AES.GCM.SealedBox(combined: record.sealed)
    return try AES.GCM.open(box, using: key(enclave, peer), authenticating: context)
  }

  func open() throws -> Data { try decode(file) }

  func save(_ clear: Data) throws {
    guard SecureEnclave.isAvailable else { throw Failure.unavailable }
    guard (1...(purpose == .login ? 512 : recoveryLimit)).contains(clear.count) else {
      throw Failure.invalid
    }
    let enclave = try SecureEnclave.P256.KeyAgreement.PrivateKey()
    let peer = P256.KeyAgreement.PrivateKey().publicKey
    let box = try AES.GCM.seal(clear, using: key(enclave, peer), authenticating: context)
    guard let bytes = box.combined else { throw Failure.invalid }
    let record = Record(
      version: 1, wrappedKey: enclave.dataRepresentation,
      peer: peer.x963Representation, sealed: bytes)
    try manager.createDirectory(
      at: directory, withIntermediateDirectories: true,
      attributes: [.posixPermissions: 0o700])
    try check(directory, type: .typeDirectory, mode: 0o700)
    var privateDirectory = directory
    var attributes = URLResourceValues()
    attributes.isExcludedFromBackup = true
    try privateDirectory.setResourceValues(attributes)

    let temp = directory.appendingPathComponent(UUID().uuidString)
    try JSONEncoder().encode(record).write(to: temp, options: .withoutOverwriting)
    defer { try? manager.removeItem(at: temp) }
    try manager.setAttributes([.posixPermissions: 0o600], ofItemAtPath: temp.path)
    var verified = try decode(temp)
    defer { verified.resetBytes(in: verified.indices) }
    guard verified == clear, Darwin.rename(temp.path, file.path) == 0 else {
      throw Failure.writeFailed
    }
  }

  func forget() throws {
    guard exists else { return }
    try check(directory, type: .typeDirectory, mode: 0o700)
    try check(directory, type: .typeDirectory, mode: 0o700)
    guard Darwin.unlink(file.path) == 0 else { throw Failure.writeFailed }
  }
}
