import SwiftUI
import UIKit

enum PosluchacColors {
    static let bgPrimary = Color(red: 0x13 / 255.0, green: 0x12 / 255.0, blue: 0x10 / 255.0)
    static let bgSecondary = Color(red: 0x19 / 255.0, green: 0x18 / 255.0, blue: 0x15 / 255.0)
    static let bgTertiary = Color(red: 0x20 / 255.0, green: 0x1E / 255.0, blue: 0x1B / 255.0)
    static let surfaceCard = Color(red: 0x26 / 255.0, green: 0x24 / 255.0, blue: 0x20 / 255.0)
    static let surfaceElevated = Color(red: 0x31 / 255.0, green: 0x2E / 255.0, blue: 0x29 / 255.0)
    static let accentAmber = Color(red: 0xE0 / 255.0, green: 0x8A / 255.0, blue: 0x44 / 255.0)
    static let accentText = Color(red: 0x14 / 255.0, green: 0x11 / 255.0, blue: 0x0E / 255.0)
    static let textPrimary = Color(red: 0xF0 / 255.0, green: 0xEC / 255.0, blue: 0xE4 / 255.0)
    static let textSecondary = Color(red: 0xA3 / 255.0, green: 0x9B / 255.0, blue: 0x8E / 255.0)
    static let textMuted = Color(red: 0x70 / 255.0, green: 0x69 / 255.0, blue: 0x5E / 255.0)
    static let dangerRed = Color(red: 0xD9 / 255.0, green: 0x53 / 255.0, blue: 0x4F / 255.0)
    static let successGreen = Color(red: 0x74 / 255.0, green: 0xA8 / 255.0, blue: 0x70 / 255.0)
}

enum Haptics {
    static func click() {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
    }

    static func threshold() {
        UIImpactFeedbackGenerator(style: .soft).impactOccurred(intensity: 0.7)
    }

    static func favourite(added: Bool) {
        if added {
            UINotificationFeedbackGenerator().notificationOccurred(.success)
        } else {
            UIImpactFeedbackGenerator(style: .light).impactOccurred(intensity: 0.6)
        }
    }

    static func queue(added: Bool) {
        if added {
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        } else {
            UINotificationFeedbackGenerator().notificationOccurred(.warning)
        }
    }
}

func hideKeyboard() {
    UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
}
