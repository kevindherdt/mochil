package net.kdhmedia.bobobooks.dashboard

import android.os.Looper
import com.sun.net.httpserver.HttpServer
import java.net.InetSocketAddress
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.Executors
import net.kdhmedia.bobobooks.auth.DeviceCredential
import net.kdhmedia.bobobooks.catalogue.BookSummary
import net.kdhmedia.bobobooks.auth.DeviceCredentialStore
import android.content.Context
import org.robolectric.annotation.Implements
import org.robolectric.annotation.Implementation
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

@Implements(DeviceCredentialStore::class)
class DashboardCredentialStoreShadow {
 @Implementation fun __constructor__(context: Context) {}
 @Implementation fun load(): DeviceCredential? = null
}

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], shadows = [DashboardCredentialStoreShadow::class])
class HomeRaceProbeTest {
 @Test fun failedRefreshKeepsPreviousContentUntilRecovery() {
  val fail = java.util.concurrent.atomic.AtomicBoolean(false)
  val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
  server.createContext("/") { ex ->
   if (fail.get()) { ex.sendResponseHeaders(503, -1); ex.close() }
   else {
    val body = if (ex.requestURI.path.endsWith("/home")) """{"reading":[{"id":"book","library_id":"books","title":"Book","authors":[]}],"listening":[],"watching":[]}""" else "[]"
    val bytes = body.toByteArray(); ex.sendResponseHeaders(200, bytes.size.toLong()); ex.responseBody.use { it.write(bytes) }
   }
  }; server.start()
  try {
   val vm = DashboardViewModel(RuntimeEnvironment.getApplication())
   DashboardViewModel::class.java.getDeclaredField("credential").apply { isAccessible = true }.set(vm, DeviceCredential("http://127.0.0.1:${server.address.port}", "test", "test"))
   fun waitFor(condition: () -> Boolean) {
    val deadline = System.nanoTime() + 5_000_000_000L
    while (!condition() && System.nanoTime() < deadline) { shadowOf(Looper.getMainLooper()).idle(); Thread.sleep(10) }
    shadowOf(Looper.getMainLooper()).idle()
    assertTrue("Timed out waiting for dashboard", condition())
   }
   vm.refresh(); waitFor { !vm.state.value.loading && vm.state.value.reading.isNotEmpty() }
   fail.set(true); vm.refresh(); waitFor { !vm.state.value.loading && vm.state.value.error != null }
   assertEquals("Book", vm.state.value.reading.single().book.title)
   fail.set(false); vm.refresh(); waitFor { !vm.state.value.loading && vm.state.value.error == null }
   assertEquals("Book", vm.state.value.reading.single().book.title)
  } finally { server.stop(0) }
 }

 @Test fun temporary404DoesNotPermanentlyDisableCombinedHome() {
  var calls = 0
  val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
  server.createContext("/") { ex ->
   calls++
   val code = if (calls == 1) 404 else 200
   val body = """{"reading":[],"listening":[],"watching":[]} """.toByteArray()
   ex.sendResponseHeaders(code, body.size.toLong()); ex.responseBody.use { it.write(body) }
  }; server.start()
  try {
   val client = DashboardClient()
   val credential = DeviceCredential("http://127.0.0.1:${server.address.port}", "test", "test")
   assertNull(client.home(credential))
   assertNotNull("Home should retry the endpoint after a temporary 404", client.home(credential))
  } finally { server.stop(0) }
 }
 @Test fun resumeDuringRefreshMustNotLeaveHomeLoading() {
  val entered = CountDownLatch(1); val release = CountDownLatch(1); val status = CountDownLatch(1)
  val homeCalls = java.util.concurrent.atomic.AtomicInteger()
  val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0)
  server.executor = Executors.newCachedThreadPool { r -> Thread(r).apply { isDaemon = true } }
  server.createContext("/") { ex ->
   if (ex.requestURI.path.endsWith("/home")) { homeCalls.incrementAndGet(); entered.countDown(); release.await(5, TimeUnit.SECONDS) }
   else if (ex.requestMethod != "GET") status.countDown()
   val body = if (ex.requestURI.path.endsWith("/home")) """{"reading":[],"listening":[],"watching":[]} """ else "[]"
   val bytes=body.toByteArray(); ex.sendResponseHeaders(200, bytes.size.toLong()); ex.responseBody.use { it.write(bytes) }
  }; server.start()
  try {
   val vm = DashboardViewModel(RuntimeEnvironment.getApplication())
   DashboardViewModel::class.java.getDeclaredField("credential").apply { isAccessible = true }.set(vm, DeviceCredential("http://127.0.0.1:${server.address.port}", "test", "test"))
   vm.refresh(); shadowOf(Looper.getMainLooper()).idle()
   assertTrue(entered.await(3, TimeUnit.SECONDS))
   vm.resumeHeld(BookSummary("id", "lib", "book", emptyList(), "", null, "", "", "", "", 0))
   shadowOf(Looper.getMainLooper()).idle(); assertTrue(status.await(3, TimeUnit.SECONDS))
   repeat(50) { shadowOf(Looper.getMainLooper()).idle(); Thread.sleep(10) }
   release.countDown()
   repeat(100) { shadowOf(Looper.getMainLooper()).idle(); Thread.sleep(10) }
   assertFalse("Home remains loading after resume overlaps a refresh", vm.state.value.loading)
   assertEquals("Resume must trigger a fresh request", 2, homeCalls.get())
  } finally { release.countDown(); server.stop(0) }
 }
}
