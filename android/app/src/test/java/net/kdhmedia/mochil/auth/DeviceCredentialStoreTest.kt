package net.kdhmedia.mochil.auth

import org.junit.Assert.assertFalse
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class DeviceCredentialStoreTest {
    @Test fun `save reports failure instead of throwing when the keystore is unavailable`() {
        val store = DeviceCredentialStore(RuntimeEnvironment.getApplication())
        assertFalse(store.save(DeviceCredential("https://media.example", "phone", "secret")))
        val encrypted = EncryptedPayloadStore(RuntimeEnvironment.getApplication(), "payload_save_test", "payload_alias")
        assertFalse(encrypted.save("payload".encodeToByteArray()))
    }
}
