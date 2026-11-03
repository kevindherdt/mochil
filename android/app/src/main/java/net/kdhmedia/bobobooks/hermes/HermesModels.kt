package net.kdhmedia.bobobooks.hermes

import org.json.JSONObject

/** Whether the chat is set up on the server and answering. Only an administrator's device gets this far. */
data class HermesStatus(val configured: Boolean, val reachable: Boolean, val name: String, val memory: Boolean)

data class HermesChat(val id: String, val title: String, val updated: Double, val count: Int)

data class HermesMessage(val role: String, val text: String) {
    val fromUser: Boolean get() = role == "user"
}

data class HermesMemory(val text: String, val date: String)

enum class HermesStepStatus { Running, Done, Failed }

/** One thing she is doing before she answers (searching, reading, remembering) or the "waiting" note while she is slow. */
data class HermesStep(val id: String, val tool: String, val detail: String, val status: HermesStepStatus)

internal fun parseHermesStatus(root: JSONObject) = HermesStatus(
    configured = root.optBoolean("configured"),
    reachable = root.optBoolean("reachable"),
    name = root.optString("name").ifBlank { "Hermes" },
    memory = root.optBoolean("memory"),
)

internal fun parseHermesChats(root: JSONObject): List<HermesChat> {
    val items = root.optJSONArray("chats") ?: return emptyList()
    return (0 until items.length()).mapNotNull { i ->
        items.optJSONObject(i)?.let { item ->
            val id = item.optString("id")
            if (id.isEmpty()) null else HermesChat(id, item.optString("title").ifBlank { "New chat" }, item.optDouble("updated", 0.0), item.optInt("count"))
        }
    }
}

internal fun parseHermesMessages(root: JSONObject): List<HermesMessage> {
    val items = root.optJSONArray("messages") ?: return emptyList()
    return (0 until items.length()).mapNotNull { i ->
        items.optJSONObject(i)?.let { item ->
            val role = item.optString("role")
            val text = item.optString("text")
            if ((role == "user" || role == "assistant") && text.isNotBlank()) HermesMessage(role, text) else null
        }
    }
}

internal fun parseHermesMemories(root: JSONObject): List<HermesMemory> {
    val items = root.optJSONArray("items") ?: return emptyList()
    return (0 until items.length()).mapNotNull { i ->
        items.optJSONObject(i)?.let { item ->
            val text = item.optString("text").trim()
            if (text.isEmpty()) null else HermesMemory(text, item.optString("date"))
        }
    }
}

/** A readable name for a tool: known ones in plain words, others from their own name. */
fun hermesToolWords(tool: String): String = when (tool) {
    "web_search" -> "Searching the web"
    "web_extract" -> "Reading a page"
    "memory" -> "Remembering"
    "session_search" -> "Looking back through our chats"
    "skill_view" -> "Checking a skill"
    "skills_list" -> "Checking her skills"
    "todo" -> "Making a list"
    "vision_analyze" -> "Looking at an image"
    "waiting" -> "Waiting"
    else -> tool.ifBlank { "working" }.replace(Regex("[_-]+"), " ").replaceFirstChar { it.uppercase() }
}
