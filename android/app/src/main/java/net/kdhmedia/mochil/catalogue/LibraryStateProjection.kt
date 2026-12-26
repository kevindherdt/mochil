package net.kdhmedia.mochil.catalogue

data class LibraryShellProjection(
    val libraries: List<LibrarySummary> = emptyList(),
    val selected: LibrarySummary? = null,
)

data class LibraryVisibilityProjection(
    val allLibraries: List<LibrarySummary> = emptyList(),
    val visibleLibraryIds: Set<String> = emptySet(),
)

fun LibraryState.shellProjection() = LibraryShellProjection(libraries, selected)

fun LibraryState.visibilityProjection(): LibraryVisibilityProjection {
    val visible = visibleSourceLibraries.ifEmpty { libraries }
    return LibraryVisibilityProjection(
        allLibraries = allLibraries,
        visibleLibraryIds = visible.mapTo(linkedSetOf()) { it.id },
    )
}

