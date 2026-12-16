package net.kdhmedia.mochil.diagnostics

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class PerformanceDiagnosticsViewModelTest {
    @Test fun uploadErrorsExplainTheRecoveryWithoutExposingResponseBodies() {
        assertTrue(diagnosticUploadMessage(DiagnosticUploadException(400)).contains("Clear"))
        assertTrue(diagnosticUploadMessage(DiagnosticUploadException(401)).contains("Reconnect"))
        assertTrue(diagnosticUploadMessage(DiagnosticUploadException(429)).contains("Wait"))
        assertTrue(diagnosticUploadMessage(java.io.IOException()).contains("reach"))
    }

    @Test fun `diagnostics upload keeps the server base path`() {
        assertEquals(
            "https://example.test/mochil/api/android/v1/diagnostics",
            diagnosticsUploadUrl("https://example.test/mochil").toString(),
        )
        assertEquals(
            "https://example.test/mochil/api/android/v1/diagnostics",
            diagnosticsUploadUrl("https://example.test/mochil/").toString(),
        )
        assertEquals(
            "https://example.test/api/android/v1/diagnostics",
            diagnosticsUploadUrl("https://example.test").toString(),
        )
    }
}
