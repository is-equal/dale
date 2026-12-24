// The measurement of the home page. The same numbers are in the last table of the page "speed", with the method.
export const measured = {
  times: [
    { tool: 'dale', seconds: 71.2 },
    { tool: 'make -j4', seconds: 73.8 },
    { tool: 'make -j8', seconds: 74.1 },
  ],
  // How much more memory dale used than make -j4, in %
  moreMemory: 5,
}
