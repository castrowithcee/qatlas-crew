// Sends the report and resolves once it is out, so that the agent does not end
// before. The time keeps the numbers in order when a file is loaded twice.
function report(fields) {
  seq = Math.max(seq, Date.now() * 1000);
  send(fields);
  return new Promise((resolve) => {
    const wait = () => (sending ? setTimeout(wait, 5) : resolve());
    wait();
  });
}
