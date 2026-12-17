plugins {
    id("com.android.library")
}

android {
    namespace = "madeleine"
    compileSdk = 37

    defaultConfig {
        minSdk = 24
    }
}

dependencies {
    // The generated code needs the runtime of the Java plugin version in buf.gen.mobile.yaml or later.
    implementation("com.google.protobuf:protobuf-javalite:4.36.2")
    implementation("androidx.lifecycle:lifecycle-process:2.8.7")
    testImplementation("junit:junit:4.13.2")
}
