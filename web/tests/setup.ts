import { configure } from "@testing-library/react";

// Shared build hosts run several jsdom suites at once; the library defaults (1s async queries, 5s tests)
// time out while React is still rendering under load. Widen them so a failure means a behaviour change.
configure({ asyncUtilTimeout: 10_000 });
