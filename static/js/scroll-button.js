let upButton = document.getElementById("btn-back-to-top");
document.addEventListener("DOMContentLoaded", function () {
    upButton.addEventListener("click", backToTop);
});
window.onscroll = function () {
    scrollFunction();
};

function scrollFunction() {
    if (
        document.body.scrollTop > 400 ||
        document.documentElement.scrollTop > 400
    ) {
        upButton.style.display = "block";
    } else {
        upButton.style.display = "none";
    }
}

function backToTop() {
    window.scrollTo({ top: 0, behavior: 'smooth' });
}