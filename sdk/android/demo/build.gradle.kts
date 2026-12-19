plugins {
    id("com.android.application")
}

android {
    namespace = "madeleine.demo"
    compileSdk = 37

    defaultConfig {
        applicationId = "madeleine.demo"
        minSdk = 30
        targetSdk = 37
    }
}

dependencies {
    implementation(project(":madeleine"))
}
