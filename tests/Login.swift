import CryptoKit
import Foundation

@main struct LoginTests {
  static func main() throws {
    let dir = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: dir) }
    let target = RouterTarget(host: "router.example", port: 22, user: "root")
    let alternate = RouterTarget(host: "router.example", port: 2222, user: "root")
    let user = RouterTarget(host: "router.example", port: 22, user: "admin")
    precondition(target.hostID != alternate.hostID && target.hostID == user.hostID)
    precondition(target.accountID != user.accountID)
    let login = RouterLogin(directory: dir, target: target, pin: "pin-a")
    let other = RouterLogin(directory: dir, target: target, pin: "pin-b")
    // Existing encrypted copies must keep their original filename and purpose
    // even though service names are now supplied by the approved adapter.
    for (purpose, legacy) in [(Vault.Purpose.service, "example"), (.previousService, "previousEXAMPLE")] {
      let vault = Vault(
        directory: dir, target: target, pin: "pin-a", purpose: purpose, serviceScope: "example")
      let context = "OpenWrt Home/recovery/v1/\(legacy)/\(target.accountID)/pin-a"
      let name = SHA256.hash(data: Data(context.utf8)).map { String(format: "%02x", $0) }.joined()
      precondition(vault.file.lastPathComponent == name + ".v1")
      let unrelated = Vault(
        directory: dir, target: target, pin: "pin-a", purpose: purpose, serviceScope: "other")
      precondition(unrelated.file != vault.file)
    }
    let password = UUID().uuidString
    try login.forget()
    if SecureEnclave.isAvailable {
      try login.save(password)
      let sealed = try Data(contentsOf: login.file)
      precondition(sealed.range(of: Data(password.utf8)) == nil)
      let restored = try login.read()
      precondition(restored == password)
      precondition((try? other.read()) == nil)
      try FileManager.default.setAttributes(
        [.posixPermissions: 0o644], ofItemAtPath: login.file.path)
      precondition((try? login.read()) == nil)
      try login.forget()
      precondition(!login.exists)
      let original = Data((0..<(96 * 1024)).map { _ in UInt8.random(in: 0...255) })
      let manual = Vault(directory: dir, target: target, pin: "pin-a", purpose: .service)
      let safety = Vault(directory: dir, target: target, pin: "pin-a", purpose: .previousService)
      let otherRouter = Vault(directory: dir, target: alternate, pin: "pin-a", purpose: .service)
      let otherKey = Vault(directory: dir, target: target, pin: "pin-b", purpose: .service)
      try manual.save(original)
      let reopened = try manual.open()
      precondition(reopened == original)
      let cipher = try Data(contentsOf: manual.file)
      precondition(cipher.range(of: original.prefix(100)) == nil && !otherKey.exists)
      for other in [safety, otherRouter, otherKey] {
        try FileManager.default.copyItem(at: manual.file, to: other.file)
        precondition((try? other.open()) == nil)
        try other.forget()
      }
      var modified = cipher
      modified[modified.count / 2] ^= 1
      try modified.write(to: manual.file)
      precondition((try? manual.open()) == nil)
      try manual.forget()
      precondition(!manual.exists)
      print(
        "Secure Enclave credentials and recovery, target and purpose binding, corruption and deletion passed"
      )
    } else {
      print("Secure Enclave unavailable, identity checks only")
    }
  }
}
